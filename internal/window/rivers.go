//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

const ordinaryRiverClass = 5

type RiverReport struct {
	ProcessClass                                                   int
	WrappedDraws                                                   int `json:",omitempty"`
	Symbols, BaseShapes, WispShapes, Triangles, CutCircles, Passes int
	Assets                                                         map[string]nap.AssetRef
	Textures                                                       map[string]SceneTexture
	Unavailable                                                    map[string]string `json:",omitempty"`
}

type riverDraw struct {
	material nodeRef
	tracks   [2]nap.TextureTrack
}

type riverTexture struct {
	name    string
	texture cachedTexture
	filter  int
	wrap    string
}

type riverMaterial struct {
	sourceDisplay sourceDisplayOneOneEmission
	shader        string
	textures      []riverTexture
	tracks        [2]nap.TextureTrack
	atlas, mask   vec2
	scale         vec2
}

const riverBase = `
uniform vec2 atlas_scale;
uniform vec2 atlas_offset;
uniform vec2 mask_offset;
uniform bool flood_pass;
uniform sampler2D base_map:filter_linear_mipmap,repeat_enable;
uniform sampler2D normal_map:filter_linear,repeat_enable;
uniform sampler2D flood_map:filter_linear_mipmap,repeat_enable;
uniform sampler2D flood_mask:filter_linear_mipmap,repeat_disable;
void fragment(){
%s
 vec2 q=UV*atlas_scale+atlas_offset;
 vec4 b;
 if(flood_pass){
  b=texture(flood_map,q);
  b.a*=texture(flood_mask,UV*0.248046875+mask_offset).a;
 }else{
  b=texture(base_map,q);
  vec3 n=2.*texture(normal_map,q).rgb-vec3(1.);
  vec3 l=2.*clamp(source_light.rgb,vec3(0.),vec3(1.))-vec3(1.);
  vec3 sun=vec3(%.9e,%.9e,%.9e)*dot(n,l)+vec3(%.9e,%.9e,%.9e);
  b.rgb=clamp(b.rgb*sun,vec3(0.),vec3(1.));
 }
 if(b.a<=0.){discard;}
 ALBEDO=display_rgb(b.rgb*visibility); ALPHA=b.a;
}
`

func (l *Land) riverModel(file string) (*nap.RiverBody, error) {
	c := &l.window.textures
	if m := c.rivers[file]; m != nil {
		return m, nil
	}
	b, e := nap.LoadRiver(c.catalog, file)
	if e != nil {
		return nil, e
	}
	if c.rivers == nil {
		c.rivers = make(map[string]*nap.RiverBody)
	}
	c.rivers[file] = b
	return b, nil
}

func (l *Land) drawRivers() (err error) {
	world := l.source
	rows, art := world.Rivers()
	if len(rows) == 0 {
		l.riverField = nil
		if u := l.units; u != nil {
			u.rivers.release(l.window, true)
			u.rivers = spatialOverlay{}
		}
		return nil
	}
	if err = l.unitViewport(l.viewport[0], l.viewport[1]); err != nil {
		return err
	}
	light, err := l.window.prepareTerrainLight(world)
	if err != nil {
		return err
	}
	if light.grid == nil {
		return errors.New("river projection lacks corresponding terrain")
	}
	if l.mapped == nil {
		if err = light.prepareDepth(l.window); err != nil {
			return err
		}
	}
	if _, err := l.prepareMapFog(world); err != nil {
		return err
	}
	size := world.Fog().Size()
	plot := light.grid.PlotSize()
	vis := l.overlayVisibility(size, light)
	report := &RiverReport{ProcessClass: ordinaryRiverClass, Symbols: len(rows), Assets: map[string]nap.AssetRef{}, Textures: map[string]SceneTexture{}, Unavailable: map[string]string{}}
	var fresh spatialOverlay
	defer func() {
		if err != nil {
			fresh.release(l.window, true)
		}
	}()
	var clocks []riverDraw
	var circles sceneCircles
	s := scene{w: l.window}
	type key struct {
		shape         *nap.RiverPart
		texture, mask int
		flood         string
	}
	field := &presentation.AmbientField{Sources: make([]presentation.AmbientSource, 0, len(rows))}
	materials := map[key]*riverMaterial{}
	for _, inst := range rows {
		file := inst.Choice.File
		model, e := l.riverModel(file)
		if e != nil {
			report.Unavailable[file] = e.Error()
			continue
		}
		pose, e := light.grid.PlaceRiver(model, inst.Choice.Rotation, [2]float32(inst.Root[:2]), inst.Bias)
		if e != nil {
			return e
		}
		body, e := model.Spatial.At(inst.Root, inst.Choice.Rotation)
		if e != nil {
			return e
		}
		field.Sources = append(field.Sources, presentation.AmbientSource{
			X: inst.At.X, Y: inst.At.Y, Serial: inst.Serial, Origin: inst.Root,
			Bound: presentation.UnitSpatialDescriptor{Center: body.Bound.Center, Radius: body.Bound.Radius},
		})
		circles.add(body)
		report.CutCircles += len(body.Circles)
		report.Assets[file] = model.AssetRef
		for i := range model.Parts {
			sh := &model.Parts[i]
			if sh.Hidden || sh.CutTree || !sh.Contour || len(sh.Data.TriangleIndices) == 0 {
				continue
			}
			k := key{shape: sh}
			uv := 0
			if sh.Base {
				k.texture = inst.Choice.Texture
				k.mask = inst.FloodCell
				k.flood = inst.FloodTexture
				uv = 1
			}
			mat := materials[k]
			if mat == nil {
				if sh.Base {
					mat, e = l.baseRiver(inst, art, plot, vis, light.sun)
				} else {
					mat, e = l.wispRiver(file, sh, plot, light)
				}
				if e != nil {
					report.Unavailable[file+"/"+sh.Name] = e.Error()
					continue
				}
				for _, binding := range mat.textures {
					tx := binding.texture
					report.Textures[tx.info.Path] = tx.info
					if sh.Base {
						mat.shader = spatialMips(mat.shader, tx, binding.filter, binding.name, binding.name, binding.wrap)
					}
				}
				materials[k] = mat
			}
			var g plotGeometry
			lighting := sh.OverlayLighting(inst.Choice.Rotation, light.sun)
			if e = appendOverlay(&g, pose.Positions[i], sh, uv, size, plot, lighting.RiverVertex); e != nil {
				return e
			}
			var part *spatialPart
			if mat.sourceDisplay.code != "" {
				part, e = l.uploadSourceDisplayOneOneOverlay(&s, &fresh, g, mat.sourceDisplay, immediateWorldPriority(report.ProcessClass), light)
			} else {
				part, e = l.uploadOverlay(&s, &fresh, g, mat.shader, immediateWorldPriority(report.ProcessClass), light)
			}
			if e != nil {
				return e
			}
			for _, b := range mat.textures {
				if e = bindSpatialTexture(part, b.name, b.texture); e != nil {
					return e
				}
			}

			order := len(fresh.parts) - 1
			s.orderWorldPass(part.node, order)
			if sh.Base {
				s.set(part.material, "set_shader_parameter", "atlas_scale", mat.scale)
				s.set(part.material, "set_shader_parameter", "atlas_offset", mat.atlas)
				s.set(part.material, "set_shader_parameter", "mask_offset", mat.mask)
				s.set(part.material, "set_shader_parameter", "flood_pass", true)
				if s.err != nil {
					return s.err
				}
				fresh.parts = append(fresh.parts, spatialPart{})
				second := &fresh.parts[len(fresh.parts)-1]
				second.node = s.add(l.units.port, "MeshInstance3D")
				s.set(second.node, "set_layer_mask", l.overlayLayer())
				if s.err != nil {
					return s.err
				}
				if e = l.repeatMaterialPass(part, second); e != nil {
					return e
				}
				if l.mapped != nil {
					fresh.addBounds(fresh.bounds[order])
				}
				s.set(second.material, "set_shader_parameter", "flood_pass", false)
				s.orderWorldPass(second.node, order+1)
				report.BaseShapes++
			} else {
				clocks = append(clocks, riverDraw{material: part.material, tracks: mat.tracks})
				report.WispShapes++
			}
			if s.err != nil {
				return s.err
			}
			report.Triangles += len(g.indices) / 3
		}
	}
	l.setCaptureAspect(&s, &fresh.spatialFigure)
	if s.err != nil {
		return s.err
	}
	if err = sampleRiverClocks(&s, clocks, light.waterSeconds); err != nil {
		return err
	}
	l.units.rivers.release(l.window, true)
	l.units.rivers = fresh
	l.riverBodies = circles.bodies
	l.riverField = field
	l.spatial.bodies = append(l.spatial.bodies, circles.bodies...)
	l.riverClocks = clocks
	l.waterClock = light
	report.Passes = len(fresh.parts)
	l.report.DrawCalls += report.Passes
	l.report.Rivers = report
	return nil
}

func (l *Land) baseRiver(inst terrain.RiverInstance, art terrain.RiverArt, plot float32, vis string, sun nap.StaticLightRig) (*riverMaterial, error) {
	t, mask := inst.Choice.Texture, inst.FloodCell
	if t < 0 || t >= 32 || mask < 0 || mask >= 16 {
		return nil, errors.New("river selection outside authored base or mask atlas")
	}
	flood := art.Flood
	if inst.FloodTexture != "" {
		flood = inst.FloodTexture
	}
	r := &riverMaterial{}
	for i, path := range []string{art.Base, art.Normal, flood, art.Mask} {
		tx, e := l.window.loadTexture(path)
		if e != nil {
			return nil, fmt.Errorf("%s: %w", path, e)
		}
		key := [4]string{"base_map", "normal_map", "flood_map", "flood_mask"}[i]
		filter := 2
		if i == 1 {
			filter = 1
		}
		wrap := "repeat_enable"
		if i == 3 {
			wrap = "repeat_disable"
		}
		r.textures = append(r.textures, riverTexture{key, tx, filter, wrap})
	}
	base := r.textures[0].texture.info
	dx, dy := float32(1)/float32(base.Width), float32(1)/float32(base.Height)
	r.scale = vec2{.25 - dx, .125 - dy}
	r.atlas = vec2{float32(t%4)*.25 + dx*.5, float32(t/4)*.125 + dy*.5}
	r.mask = vec2{float32(mask%4)*.25 + .0009765625, float32(mask/4)*.25 + .0009765625}
	r.shader = "shader_type spatial;render_mode unshaded,cull_disabled,blend_mix,depth_draw_never;" + spatialOverlayHead(plot) + fmt.Sprintf(riverBase, vis, sun.Diffuse[0]*sun.Dimmer, sun.Diffuse[1]*sun.Dimmer, sun.Diffuse[2]*sun.Dimmer, sun.Ambient[0]*sun.Dimmer, sun.Ambient[1]*sun.Dimmer, sun.Ambient[2]*sun.Dimmer)

	for _, tex := range r.textures {
		if tex.filter < 2 {
			continue
		}
		uv := "q"
		if tex.name == "flood_mask" {
			uv = "UV*0.248046875+mask_offset"
		}
		var err error
		r.shader, err = terrainMipProgram(r.shader, tex.name, tex.texture.terrainLevels, uv)
		if err != nil {
			return nil, err
		}
	}
	return r, nil
}

func (l *Land) wispRiver(file string, sh *nap.RiverPart, plot float32, light *preparedLight) (*riverMaterial, error) {
	if l == nil || l.window == nil || l.source == nil || l.source.Fog() == nil || light == nil {
		return nil, errors.New("wisp material requires its Land visibility owner and prepared light")
	}
	if sh == nil || sh.Texturing == nil || sh.Alpha == nil || sh.Alpha.Flags != 0x1201 || len(sh.Tracks) != 2 {
		return nil, errors.New("unqualified wisp texture/alpha state")
	}
	r := &riverMaterial{}
	var seen [2]bool
	for _, track := range sh.Tracks {
		j := 0
		if track.Slot == 2 {
			j = 1
		} else if track.Slot != 0 {
			return nil, fmt.Errorf("unbound wisp texture slot %d", track.Slot)
		}
		if seen[j] {
			return nil, errors.New("repeated wisp texture controller slot")
		}
		seen[j] = true
		r.tracks[j] = track
	}
	for j, name := range [2]string{"flow_a", "flow_b"} {
		k := j * 2
		if len(sh.TextureFiles) <= k || len(sh.Texturing.Textures) <= k {
			return nil, errors.New("missing wisp texture slot")
		}
		tx, e := l.window.loadModelTexture(file, sh.TextureFiles[k])
		if e != nil {
			return nil, e
		}
		desc := sh.Texturing.Textures[k]
		if _, e := textureUV(name+"_uv", name, desc); e != nil {
			return nil, e
		}
		wrap := spatialSamplerWrap(desc.Clamp)
		r.textures = append(r.textures, riverTexture{name, tx, int(desc.Filter), wrap})
	}
	var err error
	if l.units != nil && l.units.sourceDisplayProfile == sourceDisplayMIXTypedADD {
		r.sourceDisplay, err = l.emitSourceDisplayOneOne(sh, plot, light, r.textures)
		r.shader = r.sourceDisplay.code
	} else {
		vis := l.overlayVisibility(l.source.Fog().Size(), light)
		r.shader, err = riverWispProgram(sh, plot, vis, r.textures)
	}
	if err != nil {
		return nil, err
	}
	return r, nil
}

func sampleRiverClocks(s *scene, clocks []riverDraw, seconds float64) error {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return errors.New("invalid river clock")
	}
	for _, r := range clocks {
		for j, key := range [2]string{"offset_a", "offset_b"} {
			tr := &r.tracks[j]
			s.set(r.material, "set_shader_parameter", key, float64(tr.OffsetU(seconds, tr.Clock.Phase)))
		}
	}
	return s.err
}
func (l *Land) animateRivers(seconds float64) error {
	if len(l.riverClocks) == 0 {
		return nil
	}
	return sampleRiverClocks(&scene{w: l.window}, l.riverClocks, seconds)
}
