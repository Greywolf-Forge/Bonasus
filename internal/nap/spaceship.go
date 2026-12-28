// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

type NIFTextureEffect struct {
	Enabled, Clip                   bool
	Filter, Clamp, Type, Generation uint32
	Projection                      [9]float32
	Translation                     NIFVec3
	ClipValue                       uint8
	PlaneNormal                     NIFVec3
	PlaneConstant                   float32
	LegacyPS2                       [2]int16
	HasLegacyPS2                    bool
}

func (r *nifRecordReader) readTextureEffect() error {
	enabled, err := r.readDynamicEffect()
	if err != nil {
		return err
	}
	e := &NIFTextureEffect{Enabled: enabled}
	for i := range e.Projection {
		if e.Projection[i], err = readNIFFloat32(r.cursor); err != nil {
			return err
		}
	}
	if e.Translation, err = readNIFVec3(r.cursor); err != nil {
		return err
	}
	for _, v := range []*uint32{&e.Filter, &e.Clamp, &e.Type, &e.Generation} {
		if *v, err = r.cursor.u32(); err != nil {
			return err
		}
	}
	if err = r.readRef("texture"); err != nil {
		return err
	}

	if e.ClipValue, err = r.cursor.u8(); err != nil {
		return err
	}
	e.Clip = e.ClipValue != 0
	if e.PlaneNormal, err = readNIFVec3(r.cursor); err != nil {
		return err
	}
	if e.PlaneConstant, err = readNIFFloat32(r.cursor); err != nil {
		return err
	}
	if r.version <= 0x0a020000 {
		e.HasLegacyPS2 = true
		for i := range e.LegacyPS2 {
			v, err := r.cursor.u16()
			if err != nil {
				return err
			}
			e.LegacyPS2[i] = int16(v)
		}
	}
	r.environment = e
	return nil
}

type SpaceShipLight struct {
	Object              int
	Position, Direction NIFVec3
	Source              *NIFLight
}
type SpaceShipPart struct {
	Shape       RestShape
	Lights      []SpaceShipLight
	Environment string
	Sampler     NIFTextureEffect
	EnvU, EnvV  NIFVec3
}
type SpaceShipView struct {
	Root, Camera, Target int
	Eye, Aim             NIFVec3
	Lens                 NIFCameraLens
	Parts                []SpaceShipPart
}

func shipVec(v [3]float32) NIFVec3 { return NIFVec3{v[0], v[1], v[2]} }

func (r *Rig) shipWorlds(name string) (map[int]lsystem.DefinitionTransform, int, error) {
	records := r.geometry.Walk.Records
	if len(r.geometry.Walk.Roots) == 0 {
		return nil, -1, errors.New("ship model lacks first stream root")
	}
	root := int(r.geometry.Walk.Roots[0].Value)
	key := avASCIIName(name)
	found := -1
	worlds := make(map[int]lsystem.DefinitionTransform)
	var worldErr error
	if err := walkAV(records, root, func(i int) {
		if worldErr != nil {
			return
		}
		rec := records[i]
		local := rec.Local
		t := lsystem.DefinitionTransform{Rotation: local.Rotation, Translation: [3]float32{local.Translation.X, local.Translation.Y, local.Translation.Z}, Scale: local.Scale}
		if i != root {
			t, worldErr = lsystem.ComposeSceneWorldTransform(worlds[r.graph[i].parent], t, lsystem.DefinitionPrecision24)
		}
		worlds[i] = t
		if found < 0 && avASCIIName(rec.Name) == key {
			found = i
		}
	}); err != nil {
		return nil, -1, err
	}
	if worldErr != nil {
		return nil, -1, worldErr
	}
	return worlds, found, nil
}

func (r *Rig) SpaceShipView(name string) (*SpaceShipView, error) {
	records := r.geometry.Walk.Records
	worlds, index, worldErr := r.shipWorlds(name)
	if worldErr != nil {
		return nil, worldErr
	}
	v := &SpaceShipView{Root: index, Camera: -1, Target: -1}
	if v.Root < 0 || records[v.Root].Type != "NiNode" {
		return nil, fmt.Errorf("spaceship component %q absent", name)
	}
	byID := make(map[int]*RestShape, len(r.shapes))
	for i := range r.shapes {
		sh := &r.shapes[i]
		byID[int(sh.Object)] = sh
	}
	hidden := make(map[int]bool)
	if err := walkAV(records, v.Root, func(i int) {
		if worldErr != nil {
			return
		}
		rec := records[i]
		if v.Camera < 0 && rec.Camera != nil {
			v.Camera = i
			v.Lens = *rec.Camera
			v.Eye = shipVec(worlds[i].Translation)
		}
		if v.Target < 0 && strings.Contains(avASCIIName(rec.Name), ".target") {
			v.Target = i
			v.Aim = shipVec(worlds[i].Translation)
		}
		hidden[i] = rec.Flags&1 != 0 || hidden[r.graph[i].parent]
		sh := byID[i]
		if sh == nil || hidden[i] {
			return
		}
		part, err := r.shipPart(sh, worlds, SpaceShipTransform{Record: i, World: worlds[i]}, false)
		if err != nil {
			worldErr = err
			return
		}
		v.Parts = append(v.Parts, part)
	}); err != nil {
		return nil, err
	}
	if worldErr != nil {
		return nil, worldErr
	}
	if v.Camera < 0 || v.Target < 0 || len(v.Parts) == 0 || v.Lens.Orthographic {
		return nil, fmt.Errorf("incomplete spaceship view %q", name)
	}
	return v, nil
}

func (r *Rig) shipPart(source *RestShape, worlds map[int]lsystem.DefinitionTransform, placement SpaceShipTransform, animated bool) (SpaceShipPart, error) {
	p := SpaceShipPart{Shape: *source}
	sh := &p.Shape
	sh.Hidden = false
	if (!animated && sh.Bones != 0) || len(sh.Data.Normals) != len(sh.Data.Vertices) || !sh.Data.HasNormals {
		return p, errors.New("spaceship geometry has no supported normal stream")
	}

	sh.Positions = make([]NIFVec3, len(sh.Data.Vertices))
	sh.Normals = make([]NIFVec3, len(sh.Positions))
	if err := placement.Apply(sh); err != nil {
		return p, err
	}
	records := r.geometry.Walk.Records
	lights := map[int]bool{}
	for at := int(sh.Object); at >= 0; at = r.graph[at].parent {
		for _, link := range records[at].References {
			if link.Value < 0 || !strings.HasPrefix(link.Role, "effect[") {
				continue
			}
			id := int(link.Value)
			e := records[id]
			tr, ok := worlds[id]
			if !ok {
				return p, fmt.Errorf("ship effect %d outside first root", id)
			}
			if l := e.Light; l != nil {
				if lights[id] || (!l.Enabled || l.Dimmer < math.Float32frombits(0x3c23d70a)) && (!animated || e.Type == "NiDirectionalLight") {
					continue
				}
				if e.Type != "NiPointLight" && e.Type != "NiSpotLight" {
					return p, fmt.Errorf("unsupported active ship light %s", e.Type)
				}
				p.Lights = append(p.Lights, SpaceShipLight{id, shipVec(tr.Translation), NIFVec3{tr.Rotation[0], tr.Rotation[3], tr.Rotation[6]}, l})
				lights[id] = true
			}
			if env := e.Environment; env != nil && env.Enabled && env.Type == 2 && p.Environment == "" {
				target := recordLink(e, "texture")
				if target < 0 || env.Generation != 2 || env.Clip || env.Projection != ([9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}) || env.Translation != (NIFVec3{}) {
					return p, fmt.Errorf("unsupported ship environment #%d", id)
				}
				p.Environment = records[target].ExternalTexture
				p.Sampler = *env
				p.EnvU = NIFVec3{tr.Rotation[2], tr.Rotation[5], tr.Rotation[8]}
				p.EnvV = NIFVec3{-tr.Rotation[1], -tr.Rotation[4], -tr.Rotation[7]}
			}
		}
	}
	slices.SortFunc(p.Lights, func(a, b SpaceShipLight) int { return a.Object - b.Object })
	return p, nil
}

func (v *SpaceShipView) Projection(width, height int32) (vertical, near, far float32, err error) {
	if width <= 0 || height <= 0 {
		return 0, 0, 0, errors.New("empty ship viewport")
	}
	f := v.Lens.Frustum
	w, h := float32(pc24.Sub(float64(f[1]), float64(f[0]))), float32(pc24.Sub(float64(f[2]), float64(f[3])))
	diag := pc24.Sqrt(pc24.Add(pc24.Mul(float64(w), float64(w)), pc24.Mul(float64(h), float64(h))))
	angle := math.Atan(pc24.Mul(diag, .5))
	degrees := float32(pc24.Mul(pc24.Add(angle, angle), 57.29577951308232))
	aspect := float32(pc24.Div(float64((int64(width)+1)&^1), float64(height)))
	tangent := math.Tan(pc24.Mul(pc24.Mul(float64(degrees), .5), .017453292519943295))
	a := math.Atan(pc24.Div(1, float64(aspect)))
	x, y := float32(pc24.Mul(math.Cos(a), tangent)), float32(pc24.Mul(math.Sin(a), tangent))
	half := float32(pc24.Mul(float64(y), pc24.Div(float64(x), float64(y))))
	far = f[5]
	near = max(.1, f[4], float32(pc24.Div(float64(far), 10000)))
	vertical = float32(2 * math.Atan(float64(half)) * 180 / math.Pi)
	if !(w > 0 && h > 0 && near < far && vertical > 0 && vertical < 180) {
		err = errors.New("invalid ship frustum")
	}
	return
}
