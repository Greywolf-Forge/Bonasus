// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"maps"
	"math"
	"slices"
	"strings"
)

type MovieMaterial struct {
	Base    ModelMap
	Named   *MovieRigid
	Normals [][3]float32
	Lights  []MovieLight
	Pending string
}

func prepareMovieMaterial(b []byte, r *Rig, s RestShape, library string, globals map[string]NIFVec3, programErr error) MovieMaterial {
	err := validateMovieShape(b, r, s)
	if err != nil {
		return MovieMaterial{Pending: err.Error()}
	}
	base, err := r.ModelMap(s.Texturing.Textures[0].SourceTexture)
	if err != nil {
		return MovieMaterial{Pending: err.Error()}
	}
	if s.Shader != "" {
		if programErr != nil {
			return MovieMaterial{Pending: programErr.Error()}
		}
		named, e := rigidMovie(r, s, library, globals)
		if e != nil {
			return MovieMaterial{Pending: e.Error()}
		}
		return MovieMaterial{Base: base, Named: named}
	}
	normals, lights, err := movieIllumination(r, s)
	if err != nil {
		return MovieMaterial{Pending: err.Error()}
	}
	return MovieMaterial{Base: base, Normals: normals, Lights: lights}
}
func validateMovieShape(b []byte, r *Rig, s RestShape) error {
	m := r.geometry
	rs := m.Walk.Records
	if s.Shader != "" && s.Shader != "TLeaderheadShaderNoSkin_20" {
		return errors.New("named material " + s.Shader)
	}
	if len(m.Walk.Roots) == 0 || m.Walk.Roots[0].Value < 0 {
		return errors.New("missing cinematic scene root")
	}
	if s.Bones != 0 || s.Material == nil || s.Texturing == nil || s.Alpha == nil || s.Alpha.Flags != 13037 ||
		len(s.Texturing.Textures) == 0 || !s.Texturing.Textures[0].Enabled || s.Texturing.ApplyMode != 2 || (s.Shader == "" && len(s.Texturing.ShaderTextures) != 0) {
		return errors.New("requires a different source material pass")
	}
	for i, t := range s.Texturing.Textures {
		if i != 0 && t.Enabled {
			return errors.New("multiple source material stages")
		}
	}
	base := s.Texturing.Textures[0]
	if base.UVSet != 0 || base.Clamp != 3 || base.Filter != 2 || (base.HasTransform && s.Shader == "") || len(s.Data.UVSets) == 0 || len(s.Data.VertexColors) != 0 ||
		len(s.Data.Normals) != len(s.Positions) || len(s.Data.UVSets[0]) != len(s.Positions) {
		return errors.New("unprojected source vertex streams or sampler")
	}
	obj := r.graph[s.Object]
	for _, k := range slices.Sorted(maps.Keys(obj.props)) {
		id := obj.props[k]
		if ctl := recordLink(rs[id], "controller"); ctl >= 0 && !(s.Shader == "TLeaderheadShaderNoSkin_20" && k == "NiTexturingProperty" && rigidUVControllers(rs, int(ctl), int32(id))) {
			return errors.New("animated material property " + k)
		}
		switch k {
		case "NiSpecularProperty":
			if s.Shader == "" {
				return errors.New("unprojected fixed-function specular property")
			}
		case "NiAlphaProperty", "NiTexturingProperty", "NiMaterialProperty":
		case "NiZBufferProperty", "NiVertexColorProperty":
			p, err := DecodeNIFPropertyRaw(b, m.Header, rs[id])
			if err != nil {
				return err
			}
			if p.ZBuffer != nil && (p.ZBuffer.Flags != 15 || p.ZBuffer.TestFunction != 3) {
				return errors.New("unprojected ZBuffer state")
			}
			if p.VertexColor != nil && (p.VertexColor.VertexMode != 0 || p.VertexColor.LightingMode != 1) {
				return errors.New("unprojected vertex color state")
			}
		default:
			return errors.New("unprojected source property " + k)
		}
	}
	if _, ok := obj.props["NiZBufferProperty"]; !ok {
		return errors.New("no proven ZBuffer state")
	}
	if _, ok := obj.props["NiVertexColorProperty"]; !ok {
		return errors.New("no proven vertex color state")
	}
	for i := int(s.Object); i >= 0; i = r.graph[i].parent {
		if recordLink(rs[i], "controller") >= 0 {
			return errors.New("animated geometry transform")
		}
		if r.graph[i].parent < 0 && i != int(m.Walk.Roots[0].Value) {
			return errors.New("geometry outside widget scene")
		}
	}
	return nil
}

func rigidUVControllers(records []NIFRecordRange, first int, target int32) bool {
	seen := map[int]bool{}
	for i := first; i != -1; {
		if i < 0 || i >= len(records) || seen[i] {
			return false
		}
		t := records[i].TextureMotion
		if t == nil || t.Target != target {
			return false
		}
		seen[i] = true
		i = int(t.Next)
	}
	return true
}

func sceneLightRecords(r *Rig, object uint32) ([]int, error) {
	lights, maps, err := sceneEffectRecords(r, object)
	if err == nil && len(maps) != 0 {
		return nil, errors.New("affected scene uses a non-light effect")
	}
	return lights, err
}

func sceneEffectRecords(r *Rig, object uint32) (lights, maps []int, err error) {
	m := r.geometry
	rs := m.Walk.Records
	root := int(m.Walk.Roots[0].Value)
	attached := map[int]bool{}
	for i := int(object); i >= 0; i = r.graph[i].parent {
		if i != int(object) {
			for _, l := range rs[i].References {
				if strings.HasPrefix(l.Role, "effect[") && l.Value >= 0 {
					attached[int(l.Value)] = true
				}
			}
		}
	}

	device := 0
	stack := []int{root}
	seen := make(map[int]bool)
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[i] {
			return nil, nil, errors.New("aliased cinematic scene child")
		}
		seen[i] = true
		record := rs[i]
		for j := len(record.References) - 1; j >= 0; j-- {
			ref := record.References[j]
			if strings.HasPrefix(ref.Role, "child[") && ref.Value >= 0 && linkedChild(r.graph, i, j, int(ref.Value)) {
				stack = append(stack, int(ref.Value))
			}
		}
		if !attached[i] {
			continue
		}
		delete(attached, i)
		light := record.Light
		if light == nil {
			if record.Environment == nil {
				return nil, nil, errors.New("affected scene uses an unknown effect")
			}
			if record.Environment.Enabled {
				maps = append(maps, i)
			}
			continue
		}
		if !finite32(light.Dimmer) {
			return nil, nil, errors.New("nonfinite movie light dimmer")
		}
		if device == 8 || !light.Enabled || light.Dimmer < math.Float32frombits(0x3c23d70a) {
			continue
		}
		if record.Type != "NiAmbientLight" {
			device++
		}
		lights = append(lights, i)
	}
	if len(attached) != 0 {
		return nil, nil, errors.New("attached effect outside the scene clone")
	}
	return lights, maps, nil
}

func movieIllumination(r *Rig, s RestShape) ([][3]float32, []MovieLight, error) {
	m := r.geometry
	rs := m.Walk.Records
	obj := r.graph[s.Object]
	fail := func(msg string) ([][3]float32, []MovieLight, error) { return nil, nil, errors.New(msg) }
	records, err := sceneLightRecords(r, s.Object)
	if err != nil {
		return nil, nil, err
	}
	var active []MovieLight
	for _, i := range records {
		record := rs[i]
		light := record.Light
		if record.Type != "NiPointLight" {
			return fail("active light " + record.Type)
		}
		for j := r.graph[i].parent; j >= 0; j = r.graph[j].parent {
			if recordLink(rs[j], "controller") >= 0 {
				return fail("animated light " + record.Name)
			}
		}
		a := light.Attenuation
		for _, v := range []NIFVec3{light.Ambient, light.Diffuse} {
			if !finite32(v.X) || !finite32(v.Y) || !finite32(v.Z) {
				return fail("nonfinite point colour")
			}
		}
		if !finite32(a[0]) || !finite32(a[1]) || !finite32(a[2]) || a[0] < 0 || a[1] < 0 || a[2] < 0 || a == [3]float32{} {
			return fail("unresolved point attenuation")
		}
		point := MovieLight{Record: i, Source: *light}
		var err error
		if point.Position, err = vertex(r.graph[i].world.t); err != nil {
			return nil, nil, err
		}
		if ctl := recordLink(record, "controller"); ctl >= 0 {
			rec := rs[ctl]
			clock := rec.Clock
			if rec.Type != "NiLightColorController" || clock == nil || clock.Next != -1 || clock.Target != int32(i) || clock.Interpolator < 0 || rec.ColorTarget != 0 ||
				(clock.Flags|0x80) != 0x8c || clock.Frequency != 1 || clock.Phase != 0 || clock.Stop < clock.Start {
				return fail("unqualified point light controller")
			}
			ip := rs[clock.Interpolator]
			id := recordLink(ip, "point3-data")
			if ip.Type != "NiPoint3Interpolator" || id < 0 {
				return fail("missing point light interpolator")
			}
			track := rs[id].Position
			if track == nil || len(track.Keys) == 0 || (track.Mode != 1 && track.Mode != 2) {
				return fail("missing light colour track")
			}
			if err = validateTrack(*track); err != nil {
				return nil, nil, err
			}
			point.Color = track
			point.Start = clock.Start
			point.Stop = clock.Stop
		}
		active = append(active, point)
	}
	inv, e := obj.world.inverse()
	if e != nil {
		return nil, nil, e
	}
	m00, m10, m20 := obj.world.basis[0], obj.world.basis[3], obj.world.basis[6]
	scale := math.Sqrt(m00*m00 + m10*m10 + m20*m20)
	normalize := scale < 0.99 || scale > 1.01
	normals := make([][3]float32, len(s.Data.Normals))
	for i, n := range s.Data.Normals {
		raw := [3]float32{n.X, n.Y, n.Z}
		for row := range 3 {
			for k := range 3 {
				normals[i][row] += float32(inv.basis[3*k+row]) * raw[k]
			}
		}
		if normalize {
			n := normals[i]
			length := float32(math.Sqrt(float64(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])))
			if length > 0 {
				for j := range normals[i] {
					normals[i][j] /= length
				}
			}
		}
		for _, v := range normals[i] {
			if !finite32(v) {
				return fail("nonfinite transformed movie normal")
			}
		}
	}
	return normals, active, nil
}

type MovieLight struct {
	Record      int
	Source      NIFLight
	Position    NIFVec3
	Color       *KFTrack
	Start, Stop float32
}

func (l MovieLight) DiffuseAt(time float32) NIFVec3 {
	if l.Color == nil {
		return l.Source.Diffuse
	}
	t := min(l.Stop, max(l.Start, time))
	component := func(i int) float32 { return max(float32(0), min(float32(1), channel(*l.Color, t, i))) }
	return NIFVec3{component(0), component(1), component(2)}
}
