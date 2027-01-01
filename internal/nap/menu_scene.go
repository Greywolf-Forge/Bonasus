// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"bonasusx5/internal/assets"
)

type MenuScene struct {
	AssetRef
	Channels *InlineRig
	Camera   int
	Lens     NIFCameraLens
	Lights   [][]StaticLightRig
	effects  []int
}

func LoadMenuScene(c *assets.Catalog, path string) (*MenuScene, error) {
	data, asset, e := sourceBytes(c, path)
	if e != nil {
		return nil, e
	}
	geometry, e := DecodeGeometry(data)
	if e != nil {
		return nil, e
	}
	walk := geometry.Walk
	if len(walk.Roots) == 0 || walk.Roots[0].Value < 0 || walk.Records[walk.Roots[0].Value].Type != "NiNode" {
		return nil, errors.New("menu scene requires a NiNode in root slot zero")
	}
	walk.Roots = walk.Roots[:1]
	selected := make(map[int32]bool)
	camera := -1
	if e = visitInlineOwners(walk, func(id int32, _ int) error {
		selected[id] = true
		rec := &walk.Records[id]
		if camera < 0 && rec.Camera != nil {
			camera = int(id)
		}
		if rec.Type == "NiParticleSystem" || rec.Type == "NiMeshParticleSystem" {
			return fmt.Errorf("menu scene %s #%d requires particle execution", rec.Type, id)
		}
		return nil
	}); e != nil {
		return nil, e
	}
	if camera < 0 {
		return nil, errors.New("menu scene root does not reach a NiCamera")
	}
	geometry.Shapes = slices.DeleteFunc(geometry.Shapes, func(sh Shape) bool { return !selected[int32(sh.Object)] })
	rig, e := geometry.prepareRig(data)
	if e != nil {
		return nil, e
	}
	source, e := prepareInlineChannels(rig, walk, true)
	if e != nil {
		return nil, e
	}
	source.wholeScene = true
	m := &MenuScene{AssetRef: asset, Channels: source, Camera: camera, Lens: *walk.Records[camera].Camera}
	m.Lights = make([][]StaticLightRig, len(geometry.Shapes))
	m.effects = make([]int, len(geometry.Shapes))
	for i, shape := range geometry.Shapes {
		lights, maps, err := sceneEffectRecords(rig, shape.Object)
		if err != nil {
			return nil, err
		}
		m.effects[i] = -1
		if len(maps) > 1 {
			return nil, errors.New("menu shape has several texture effects")
		} else if len(maps) == 1 {
			m.effects[i] = maps[0]
		}
		for _, id := range lights {
			light, err := menuStaticLight(rig, id)
			if err != nil {
				return nil, err
			}
			m.Lights[i] = append(m.Lights[i], light)
		}
	}
	return m, nil
}

func (m *MenuScene) NewWorldPicker(climate, gloss, decal string, scale float32) (*InlinePlayback, error) {
	if !finite32(scale) || scale <= 0 || climate == "" || gloss == "" || decal == "" {
		return nil, errors.New("incomplete world preview settings")
	}
	p := m.Channels.Instance()
	rig := m.Channels.rig
	records := rig.geometry.Walk.Records
	bound := false
	for i := range p.Pose.Shapes {
		sh := &p.Pose.Shapes[i]
		if sh.Material == nil || !strings.EqualFold(records[sh.materialID].Name, "GlobeMix") {
			continue
		}
		if sh.Texturing == nil || len(sh.Texturing.Textures) <= 6 || len(sh.TextureFiles) <= 6 ||
			!sh.Texturing.Textures[0].Enabled || !sh.Texturing.Textures[3].Enabled || !sh.Texturing.Textures[6].Enabled {
			return nil, fmt.Errorf("incomplete world preview texture slots on %s", sh.Name)
		}
		sh.TextureFiles = slices.Clone(sh.TextureFiles)
		sh.TextureFiles[0], sh.TextureFiles[3], sh.TextureFiles[6] = climate, gloss, decal
		bound = true
		for id := int(sh.Object); id >= 0; id = rig.graph[id].parent {
			r := &records[id]
			if strings.EqualFold(r.Name, "SCALE") {
				node := PoseNode{Local: *r.Local, Hidden: r.Flags&1 != 0}
				node.Local.Scale = scale
				p.nodes[id] = node
				break
			}
		}
	}
	if !bound {
		return nil, errors.New("world preview model has no GlobeMix material")
	}
	return p, nil
}

func menuStaticLight(r *Rig, id int) (StaticLightRig, error) {
	rs := r.geometry.Walk.Records
	record := rs[id]
	if !validCurrentLight(record.Light) {
		return StaticLightRig{}, fmt.Errorf("invalid menu light %s #%d", record.Type, id)
	}
	for _, ref := range record.References {
		if strings.HasPrefix(ref.Role, "affected-node[") && ref.Value >= 0 {
			return StaticLightRig{}, fmt.Errorf("menu light #%d has node exclusions", id)
		}
	}
	var chain []int
	for i := id; i >= 0; i = r.graph[i].parent {
		if recordLink(rs[i], "controller") >= 0 {
			return StaticLightRig{}, fmt.Errorf("menu light #%d has an animated transform or colour", id)
		}
		chain = append(chain, i)
	}
	l := record.Light
	out := StaticLightRig{Dimmer: l.Dimmer, Enabled: true, DirectionalExclusionsEmpty: true,
		Ambient: [3]float32{l.Ambient.X, l.Ambient.Y, l.Ambient.Z}}
	switch record.Type {
	case "NiAmbientLight":
		return out, nil
	case "NiPointLight", "NiSpotLight":
		pos, err := vertex(r.graph[id].world.t)
		if err != nil {
			return StaticLightRig{}, err
		}
		a := l.Attenuation
		if a == [3]float32{} || a[0] < 0 || a[1] < 0 || a[2] < 0 || (record.Type == "NiSpotLight") != (l.Spot != nil) {
			return StaticLightRig{}, fmt.Errorf("invalid menu light attenuation or cone #%d", id)
		}
		out.Point = &MovieLight{Record: id, Position: pos, Source: *l}
	case "NiDirectionalLight":
	default:
		return StaticLightRig{}, fmt.Errorf("menu scene needs active %s #%d", record.Type, id)
	}
	out.Direction = lightDirection(rs, chain)
	out.Diffuse = [3]float32{l.Diffuse.X, l.Diffuse.Y, l.Diffuse.Z}
	out.Specular = [3]float32{l.Specular.X, l.Specular.Y, l.Specular.Z}
	for i := range 3 {
		if !finite32(out.Direction[i]) || !finite32(out.Ambient[i]) || !finite32(out.Diffuse[i]) || !finite32(out.Specular[i]) {
			return StaticLightRig{}, fmt.Errorf("menu light #%d has nonfinite inputs", id)
		}
	}
	return out, nil
}

func (m *MenuScene) Reflection(p *Pose, shape int) (*PlainReflection, error) {
	if m.effects[shape] < 0 {
		return nil, nil
	}
	return p.plainReflection(m.effects[shape])
}

func (m *MenuScene) BoundDepth(p *Pose, i int) float64 {
	sh := &p.Shapes[i]
	pos := p.world[sh.Object].apply(point(sh.Data.Bounds.Center))
	cam := p.world[m.Camera]
	return (pos[0]-cam.t[0])*cam.basis[0] + (pos[1]-cam.t[1])*cam.basis[3] + (pos[2]-cam.t[2])*cam.basis[6]
}

func (m *MenuScene) View(p *Pose, width, height int32) (MovieView, [4]float32, error) {
	vp := m.Lens.Viewport
	f := m.Lens.Frustum
	if p == nil || p.rig != m.Channels.rig || width <= 0 || height <= 0 || m.Lens.Orthographic {
		return MovieView{}, vp, errors.New("invalid menu scene camera or extent")
	}
	for _, v := range f {
		if !finite32(v) {
			return MovieView{}, vp, errors.New("nonfinite menu frustum")
		}
	}
	if f[0] >= 0 || f[1] <= 0 || f[2] <= 0 || f[3] >= 0 || f[4] <= 0 || f[5] <= f[4] {
		return MovieView{}, vp, errors.New("invalid menu scene frustum")
	}
	aspect := float64(width) / float64(height)
	top := math.Hypot(float64(f[1]-f[0]), float64(f[2]-f[3])) * .5 / math.Hypot(1, 4.0/3)
	if aspect >= 4.0/3 {
		top = math.Min(float64(f[2]), float64(f[1])/aspect)
		vp = [4]float32{0, 1, 1, 0}
	} else {
		span := float32(aspect * 0.75 * 0.5)
		vp[2], vp[3] = 0.5+span, 0.5-span
	}
	return viewFromWorld(p.world[m.Camera], top, f), vp, nil
}
