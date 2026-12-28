// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

type LeaderPass struct {
	pose          *Pose
	Shapes        []int
	lights        map[string]NIFVec3
	maps, pending [4]ModelMap
	prepared      bool
}

func (p *Pose) LeaderPass() (*LeaderPass, error) {
	if p == nil || p.rig == nil || p.current != nil {
		return nil, errors.New("portrait requires an ordinary model pose")
	}
	root, err := CurrentSourceCallerFirstNode.selectRootRecord(p.rig)
	if err != nil {
		return nil, err
	}
	out := &LeaderPass{pose: p, Shapes: make([]int, 0, len(p.Shapes)), lights: make(map[string]NIFVec3)}
	records := p.rig.geometry.Walk.Records
	indices := make(map[int]int, len(p.Shapes))
	for i := range p.Shapes {
		object := int(p.Shapes[i].Object)
		if object >= len(records) {
			return nil, errors.New("portrait shape outside model")
		}
		if _, ok := indices[object]; ok {
			return nil, errors.New("duplicate portrait geometry")
		}
		indices[object] = i
	}
	err = walkAV(records, root, func(i int) {
		if index, ok := indices[i]; ok {
			out.Shapes = append(out.Shapes, index)
		}
		if records[i].Light != nil {
			p.leaderLight(out.lights, i)
		}
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (p *Pose) leaderLight(out map[string]NIFVec3, i int) {
	records := p.rig.geometry.Walk.Records
	record := &records[i]
	for _, ref := range record.References {
		if !strings.HasPrefix(ref.Role, "extra[") || ref.Value < 0 || records[ref.Value].Type != "NiStringExtraData" {
			continue
		}
		for _, line := range strings.Split(records[ref.Value].ExtraString, "\n") {
			line = strings.TrimSpace(line)
			if len(line) < 4 || !strings.EqualFold(line[:4], "GSC:") {
				continue
			}
			name, getter, _ := strings.Cut(line[4:], "=")
			var v NIFVec3
			switch strings.TrimSpace(getter) {
			case "position", "wpos":
				t := p.world[i].t
				v = NIFVec3{X: float32(t[0]), Y: float32(t[1]), Z: float32(t[2])}
			case "ambient":
				v = dimmed(record.Light.Ambient, record.Light.Dimmer)
			case "diffuse":
				v = dimmed(record.Light.Diffuse, record.Light.Dimmer)
			case "specular":
				v = dimmed(record.Light.Specular, record.Light.Dimmer)
			default:
				continue
			}
			if finite32(v.X) && finite32(v.Y) && finite32(v.Z) {
				out[strings.TrimSpace(name)] = v
			}
		}
	}
}

func dimmed(v NIFVec3, k float32) NIFVec3 { return NIFVec3{X: v.X * k, Y: v.Y * k, Z: v.Z * k} }

func (pass *LeaderPass) Material(ordinal int) (*MovieRigid, error) {
	pass.pending, pass.prepared = [4]ModelMap{}, false
	if ordinal < 0 || ordinal >= len(pass.Shapes) {
		return nil, errors.New("shape outside portrait draw")
	}
	index := pass.Shapes[ordinal]
	p, lights := pass.pose, pass.lights
	s := &p.Shapes[index]
	if s.Shader != "TLeaderheadShader_20" && s.Shader != "TLeaderheadShaderNoSkin_20" {
		return nil, nil
	}
	if skin := p.rig.skins[index]; skin != nil && skin.indexed != nil {
		return nil, errors.New("partitioned leaderhead skin")
	}
	n := len(s.Positions)
	if n == 0 || len(s.Data.Normals) != n || len(s.Data.Tangents) != n || len(s.Data.Bitangents) != n {
		return nil, errors.New("leaderhead shape lacks its tangent basis")
	}
	if s.Texturing == nil {
		return nil, errors.New("leaderhead shape lacks its maps")
	}
	out := &MovieRigid{World: NIFMatrix3Raw{0: 1, 4: 1, 8: 1}, Inverse: NIFMatrix3Raw{0: 1, 4: 1, 8: 1}}

	out.Maps = pass.maps
	var wrote [4]bool
	for _, v := range s.Texturing.ShaderTextures {
		if !v.Texture.Enabled {
			continue
		}
		id, src := v.ShaderID, v.Texture.SourceTexture
		if id >= uint32(len(out.Maps)) || wrote[id] {
			return nil, fmt.Errorf("invalid leaderhead shader texture %d source %d", id, src)
		}
		wrote[id] = true
		if src == -1 {
			continue
		}
		m, err := p.rig.ModelMap(src)
		if err != nil {
			return nil, err
		}
		out.Maps[id] = m
	}
	for i := range out.Position {
		out.Position[i] = lights[fmt.Sprintf("f3LightPos%d", i+1)]
		out.Diffuse[i] = lights[fmt.Sprintf("f3DiffuseColor%d", i+1)]
		out.Specular[i] = lights[fmt.Sprintf("f4SpecularColor%d", i+1)]
	}
	out.Ambient = lights["f3Ambient"]

	pass.pending, pass.prepared = out.Maps, true
	return out, nil
}

func (pass *LeaderPass) Bound() error {
	if !pass.prepared {
		return errors.New("no pending leaderhead material")
	}
	pass.maps, pass.pending, pass.prepared = pass.pending, [4]ModelMap{}, false
	return nil
}

type PlainLight struct {
	Source    NIFLight
	Position  NIFVec3
	Direction *NIFVec3
}

type PlainReflection struct {
	File          string
	Filter, Clamp uint32
	U, V          NIFVec3
}

type PlainLighting struct {
	Ambient    NIFVec3
	Lights     []PlainLight
	Reflection *PlainReflection
}

func (p *Pose) plainReflection(id int) (*PlainReflection, error) {
	record, b := &p.rig.geometry.Walk.Records[id], &p.world[id].basis
	effect, source := record.Environment, recordLink(*record, "texture")
	if effect.Type != 2 || effect.Generation != 2 || source < 0 || effect.Clip {
		return nil, fmt.Errorf("texture effect %d/%d", effect.Type, effect.Generation)
	}
	return &PlainReflection{
		File: p.rig.geometry.Walk.Records[source].ExternalTexture, Filter: effect.Filter, Clamp: effect.Clamp,
		U: NIFVec3{X: float32(b[2]), Y: float32(b[5]), Z: float32(b[8])},
		V: NIFVec3{X: float32(-b[1]), Y: float32(-b[4]), Z: float32(-b[7])},
	}, nil
}

func (p *Pose) PlainLighting(index int) (PlainLighting, error) {
	var out PlainLighting
	records, maps, err := sceneEffectRecords(p.rig, p.Shapes[index].Object)
	if err != nil {
		return out, err
	}
	if len(maps) > 1 {
		return out, errors.New("several texture effects")
	}
	for _, i := range maps {
		if out.Reflection, err = p.plainReflection(i); err != nil {
			return out, err
		}
	}
	for _, i := range records {
		record, world := &p.rig.geometry.Walk.Records[i], &p.world[i]
		light := PlainLight{Source: *record.Light}
		if light.Position, err = vertex(world.t); err != nil {
			return out, err
		}
		switch record.Type {
		case "NiAmbientLight":
			v := dimmed(light.Source.Ambient, light.Source.Dimmer)
			out.Ambient = NIFVec3{X: out.Ambient.X + v.X, Y: out.Ambient.Y + v.Y, Z: out.Ambient.Z + v.Z}
			continue
		case "NiPointLight":
			if light.Source.Attenuation == [3]float32{} {
				return out, errors.New("light without attenuation")
			}
		case "NiDirectionalLight":

			b := world.basis
			light.Direction = &NIFVec3{X: float32(b[0]), Y: float32(b[3]), Z: float32(b[6])}
			if *light.Direction == (NIFVec3{}) {
				return out, errors.New("light without direction")
			}
		default:
			return out, errors.New("active light " + record.Type)
		}
		out.Lights = append(out.Lights, light)
	}
	a := &out.Ambient
	a.X, a.Y, a.Z = min(a.X, 1), min(a.Y, 1), min(a.Z, 1)
	return out, nil
}

func (p *Pose) LeaderBasis(index int, normal, tangent, binormal [][3]float32) error {
	s := &p.Shapes[index]
	n := len(s.Positions)
	streams := [3][]NIFVec3{s.Data.Normals, s.Data.Bitangents, s.Data.Tangents}
	targets := [3][][3]float32{normal, tangent, binormal}
	for i := range streams {
		if targets[i] == nil {
			continue
		}
		if len(streams[i]) != n || len(targets[i]) != n {
			return errors.New("leaderhead basis changed size")
		}
		clear(targets[i])
	}

	add := func(m *affine, vertex int, weight float64) {
		for i, stream := range streams {
			if targets[i] == nil {
				continue
			}
			v, out := stream[vertex], &targets[i][vertex]
			x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
			out[0] += float32((m.basis[0]*x + m.basis[1]*y + m.basis[2]*z) * weight)
			out[1] += float32((m.basis[3]*x + m.basis[4]*y + m.basis[5]*z) * weight)
			out[2] += float32((m.basis[6]*x + m.basis[7]*y + m.basis[8]*z) * weight)
		}
	}
	unit := func(m *affine) float64 {
		if l := math.Sqrt(m.basis[0]*m.basis[0] + m.basis[3]*m.basis[3] + m.basis[6]*m.basis[6]); l > 1e-9 {
			return 1 / l
		}
		return 1
	}
	world := p.world[s.Object]
	skin := p.rig.skins[index]
	if skin == nil {
		for i := range n {
			add(&world, i, unit(&world))
		}
	} else {
		inverse, err := p.world[skin.instance.SkeletonRoot].inverse()
		if err != nil {
			return err
		}
		relative := world.compose(matrix(&skin.data.Transform)).compose(inverse)
		for i, bone := range skin.data.Bones {
			m := relative.compose(p.world[skin.instance.Bones[i]]).compose(matrix(&bone.Transform))
			k := unit(&m)
			for _, w := range bone.Weights {
				add(&m, int(w.Vertex), float64(w.Weight)*k)
			}
		}
	}
	return nil
}
