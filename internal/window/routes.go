//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
	"errors"
	"fmt"
	"math"
	"strings"
)

type RouteReport struct {
	WrappedDraws                            int `json:",omitempty"`
	Instances                               []terrain.RouteInstance
	Shapes, Triangles, CutCircles, Animated int
	Batches                                 int
	Assets                                  map[string]nap.AssetRef
	Textures                                map[string]SceneTexture
	Unavailable                             map[string]string `json:",omitempty"`
}
type routePartID struct {
	serial uint64
	path   string
	object uint32
}
type routeClock struct {
	id       routePartID
	material nodeRef
	shape    *nap.RiverPart
	age      float64
}

func (w *Window) routeNIF(name string) (*nap.RiverBody, error) {
	c := &w.textures
	if b := c.routes[name]; b != nil {
		return b, nil
	}
	b, e := nap.LoadRoute(c.catalog, name)
	if e != nil {
		return nil, e
	}
	if c.routes == nil {
		c.routes = make(map[string]*nap.RiverBody)
	}
	c.routes[name] = b
	return b, nil
}
func routeShader(sh *nap.RiverPart, visibility string, plot float32) (string, error) {
	if sh.Shader != "" || sh.Texturing == nil || len(sh.Texturing.Textures) == 0 || len(sh.TextureFiles) == 0 || sh.TextureFiles[0] == "" || sh.Material == nil {
		return "", errors.New("unbound route base material")
	}
	for _, path := range sh.TextureFiles[1:] {
		if path != "" {
			return "", errors.New("unbound route texture stage")
		}
	}
	d := sh.Texturing.Textures[0]
	if !d.Enabled || int(d.UVSet) >= len(sh.Data.UVSets) || d.Filter != 2 || d.Clamp != 3 {
		return "", errors.New("unbound route sampler")
	}
	mode, output, err := spatialBlend(sh.Alpha)
	if err != nil {
		return "", err
	}
	alpha, cut := "v.a", ""
	if sh.Texturing.ApplyMode == 2 {
		alpha = "v.a*source_light.a*opacity"
	} else if sh.Texturing.ApplyMode != 0 {
		return "", errors.New("unbound route texture combiner")
	}
	if sh.Alpha != nil {
		cut = spatialAlphaCut(sh.Alpha)
	}
	if !spatialConvertsOutput(mode) {
		output = "ALBEDO=display_rgb(ALBEDO);" + output
	}
	uv, tr := "UV", ""
	if d.HasTransform {
		var e error
		tr, e = textureUV("route_uv", "base_map", d)
		if e != nil {
			return "", e
		}
		uv = "route_uv(UV,u_offset)"
	}
	color := "v.rgb"
	if sh.Texturing.ApplyMode == 2 {
		color += "*source_light.rgb"
	}
	raster, err := spatialBodyRaster(&sh.RestShape, false)
	if err != nil {
		return "", err
	}
	return "shader_type spatial;render_mode unshaded," + raster + "," + mode + ";" + spatialOverlayHead(plot) +
		"uniform sampler2D base_map:filter_linear_mipmap,repeat_enable; uniform float opacity=1.; uniform float u_offset=0.;" + tr +
		"void fragment(){" + visibility + "vec4 v=texture(base_map," + uv + ");float alpha=" + alpha + ";" + cut + "ALBEDO=" + color + "*visibility;" + output + "}", nil
}

func routeOneOneProgram(sh *nap.RiverPart, visibility string, plot float32, tex cachedTexture, class int) (string, int, error) {
	if sh == nil || sh.Hidden || sh.CutTree || sh.Bones != 0 || sh.SkinIssue != "" ||
		!sourceDisplayOrdinaryOneOneCandidate(&sh.RestShape) || sh.Alpha.Flags&0x200 != 0 ||
		sh.Texturing == nil || sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) == 0 ||
		len(sh.Texturing.ShaderTextures) != 0 || len(sh.Tracks) != 1 || sh.Tracks[0].Slot != 0 ||
		!sh.Texturing.Textures[0].HasTransform || sh.Specular != nil && sh.Specular.Flags&1 != 0 ||
		sh.Raster.Vertex == nil || sh.Raster.Vertex.Light != 1 || sh.Raster.Vertex.Vertex != 2 ||
		sh.Raster.Depth == nil || sh.Raster.Depth.TestFunction != 3 || sh.Raster.Depth.Flags != 13 || sh.Raster.Stencil != nil {
		return "", 0, errors.New("route ONE/ONE requires a single animated MODULATE reader and tested read-only depth")
	}
	if _, err := sourceDisplayOrdinaryOneOneAlpha(sh.Alpha); err != nil {
		return "", 0, err
	}
	for _, layer := range sh.Texturing.Textures[1:] {
		if layer.Enabled {
			return "", 0, errors.New("route ONE/ONE has an additional enabled reader")
		}
	}
	code, err := routeShader(sh, visibility, plot)
	if err != nil {
		return "", 0, err
	}
	code, priority := worldMaterialOrder(code, &sh.RestShape, class)
	code = spatialMips(code, tex, 2, "base_map", "base_map", "repeat_enable")
	return code, priority, routeOneOneCodePostcondition(code)
}

func routeOneOneCodePostcondition(code string) error {
	const tail = "float alpha=v.a*source_light.a*opacity;ALBEDO=v.rgb*source_light.rgb*visibility;ALBEDO=display_rgb(ALBEDO);ALPHA=0.;}"
	if !strings.HasSuffix(code, tail) || strings.Count(code, spatialDisplayRGB) != 1 ||
		strings.Count(code, "display_rgb(") != 2 || strings.Count(code, "void fragment()") != 1 ||
		strings.Count(code, "ALBEDO=") != 2 || strings.Count(code, "ALPHA=") != 1 ||
		strings.Count(code, "blend_premul_alpha") != 1 || strings.Count(code, "route_uv(UV,u_offset)") != 1 ||
		strings.Contains(code, "source_color") {
		return errors.New("route ONE/ONE changed its UV, primary or alpha-independent output")
	}
	return nil
}

func (l *Land) emitRouteOneOne(sh *nap.RiverPart, plot float32, light *preparedLight, tex cachedTexture, class int) (sourceDisplayOneOneEmission, int, error) {
	target, err := l.overlayOneOneTarget(light)
	if err != nil {
		return sourceDisplayOneOneEmission{}, 0, err
	}
	if tex.ref == nil {
		return sourceDisplayOneOneEmission{}, 0, errors.New("route ONE/ONE lost its physical BASE")
	}
	code, priority, err := routeOneOneProgram(sh, l.overlayVisibility(l.source.Fog().Size(), light), plot, tex, class)
	if err != nil {
		return sourceDisplayOneOneEmission{}, 0, err
	}
	return sourceDisplayOneOneEmission{code: code, target: target, route: true}, priority, nil
}

type routeBatch struct {
	priority int32
	geometry plotGeometry
	shader   string
	oneOne   bool
	texture  cachedTexture
	clock    routeClock
	moving   bool
}

func (l *Land) drawRoutes(previous *Land) (err error) {
	world := l.source
	rows := world.Routes()
	if len(rows) == 0 {
		if l.units != nil {
			l.units.routes.release(l.window, true)
			l.units.routes = spatialOverlay{}
		}
		return nil
	}
	if err = l.unitViewport(l.viewport[0], l.viewport[1]); err != nil {
		return err
	}
	light, e := l.window.prepareTerrainLight(world)
	if e != nil {
		return e
	}
	if light.grid == nil {
		return errors.New("route bodies have no active relief")
	}
	if l.mapped == nil {
		if e = light.prepareDepth(l.window); e != nil {
			return e
		}
	}
	if _, e := l.prepareMapFog(world); e != nil {
		return e
	}
	size := world.Fog().Size()
	plot := light.grid.PlotSize()
	vis := l.overlayVisibility(size, light)

	result := &RouteReport{Instances: rows, Assets: map[string]nap.AssetRef{}, Textures: map[string]SceneTexture{}, Unavailable: map[string]string{}}
	var batches []*routeBatch
	var circles sceneCircles
	class := world.TerrainBodyClass(4)
	fixed := make(map[*nap.RiverPart]*routeBatch)
	oldAge := map[routePartID]float64{}
	if previous != nil {
		for _, c := range previous.routeClocks {
			oldAge[c.id] = c.age
		}
	}
	for _, row := range rows {
		c := row.Choice
		b, e := l.window.routeNIF(c.File)
		if e != nil {
			result.Unavailable[c.File] = e.Error()
			continue
		}
		result.Assets[c.File] = b.AssetRef
		pose, e := light.grid.PlaceRiver(b, c.Quarter, [2]float32(row.Root[:2]), row.Bias)
		if e != nil {
			return e
		}
		cuts, e := nap.RouteCircles(pose.Positions)
		if e != nil {
			return e
		}
		circles.add(cuts)
		result.CutCircles += len(cuts.Circles)
		for i := range b.Parts {
			sh := &b.Parts[i]
			if sh.Hidden || sh.CutTree || len(sh.Data.TriangleIndices) == 0 {
				continue
			}
			label := c.File + "/" + sh.Name
			if len(sh.Tracks) > 1 || len(sh.Tracks) == 1 && sh.Tracks[0].Slot != 0 {
				result.Unavailable[label] = "unbound route texture controller"
				continue
			}
			moving := c.Animated && (len(sh.Tracks) != 0 || sh.Opacity != nil && len(sh.Opacity.Keys.Keys) > 1)

			shared := !moving && (sh.Alpha == nil || sh.Alpha.Flags&0x2001 != 1)
			out := fixed[sh]
			if !shared || out == nil || out.priority != row.RenderPriority || len(out.geometry.point) > math.MaxInt32/3-len(pose.Positions[i]) || len(out.geometry.indices) > math.MaxInt32-len(sh.Data.TriangleIndices) {
				typed := l.units.sourceDisplayProfile == sourceDisplayMIXTypedADD && sourceDisplayOrdinaryOneOneCandidate(&sh.RestShape)
				var code string
				if typed {
					if len(sh.TextureFiles) == 0 || sh.TextureFiles[0] == "" {
						return fmt.Errorf("route %s object %d: missing ONE/ONE base texture", c.File, sh.Object)
					}
				} else if code, e = routeShader(sh, vis, plot); e != nil {
					result.Unavailable[label] = e.Error()
					continue
				}
				tex, e := l.window.loadModelTexture(c.File, sh.TextureFiles[0])
				if e != nil {
					result.Unavailable[label] = e.Error()
					continue
				}
				id := routePartID{row.Serial, c.File, sh.Object}
				out = &routeBatch{priority: row.RenderPriority, texture: tex, shader: code, oneOne: typed, clock: routeClock{id: id, shape: sh, age: oldAge[id]}, moving: moving}
				batches = append(batches, out)
				if shared {
					fixed[sh] = out
				}
			}
			lighting := sh.OverlayLighting(c.Quarter, light.sun)
			if e := appendOverlay(&out.geometry, pose.Positions[i], sh, int(sh.Texturing.Textures[0].UVSet), size, plot, lighting.RouteVertex); e != nil {
				result.Unavailable[label] = e.Error()
				continue
			}
			result.Shapes++
			result.Triangles += len(sh.Data.TriangleIndices) / 3
		}
	}
	var fresh spatialOverlay
	var clocks []routeClock
	defer func() {
		if err != nil {
			fresh.release(l.window, true)
		}
	}()
	s := scene{w: l.window}
	for _, batch := range batches {
		g := batch.geometry
		if len(g.indices) == 0 {
			continue
		}
		var part *spatialPart
		sh := batch.clock.shape
		if batch.oneOne {
			emission, priority, err := l.emitRouteOneOne(sh, plot, light, batch.texture, class)
			if err != nil {
				return fmt.Errorf("route %s object %d: %w", batch.clock.id.path, sh.Object, err)
			}
			part, e = l.uploadSourceDisplayOneOneOverlay(&s, &fresh, g, emission, relativeToLand(class, batch.priority, priority), light)
		} else {
			code, priority := worldMaterialOrder(batch.shader, &sh.RestShape, class)
			code = spatialMips(code, batch.texture, 2, "base_map", "base_map", "repeat_enable")
			part, e = l.uploadOverlay(&s, &fresh, g, code, relativeToLand(class, batch.priority, priority), light)
		}
		if e != nil {
			return fmt.Errorf("route %s object %d: %w", batch.clock.id.path, sh.Object, e)
		}
		if e = bindSpatialTexture(part, "base_map", batch.texture); e != nil {
			return e
		}

		clock := batch.clock
		clock.material = part.material
		if e = clock.sample(l.window); e != nil {
			return e
		}
		if batch.moving {
			clocks = append(clocks, clock)
			result.Animated++
		}
		result.Textures[batch.texture.info.Path] = batch.texture.info
	}
	l.setCaptureAspect(&s, &fresh.spatialFigure)
	if s.err != nil {
		return s.err
	}
	l.units.routes.release(l.window, true)
	l.units.routes = fresh
	l.routeBodies = circles.bodies
	l.spatial.bodies = append(l.spatial.bodies, circles.bodies...)
	l.routeClocks = clocks
	result.Batches = len(fresh.parts)
	l.report.Routes = result
	l.report.DrawCalls += result.Batches
	return nil
}

func (c *routeClock) sample(w *Window) error {
	sh := c.shape
	alpha := sh.Opacity.At(c.age, sh.Material.Alpha)
	u := sh.Texturing.Textures[0].Transform.Offset.X
	if len(sh.Tracks) != 0 {
		t := &sh.Tracks[0]
		u = t.OffsetU(c.age, t.Clock.Phase)
	}
	s := scene{w: w}
	s.set(c.material, "set_shader_parameter", "opacity", float64(alpha))
	s.set(c.material, "set_shader_parameter", "u_offset", float64(u))
	return s.err
}
func (l *Land) animateRoutes(delta float64) error {
	if math.IsNaN(delta) || math.IsInf(delta, 0) || delta < 0 {
		return errors.New("invalid route clock")
	}
	for i := range l.routeClocks {
		c := &l.routeClocks[i]
		c.age += delta
		if e := c.sample(l.window); e != nil {
			return e
		}
	}
	return nil
}
