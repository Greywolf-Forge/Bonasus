//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"image"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/terrain"
)

const ordinaryWaterClass = 6

const plotWaterShader = `shader_type spatial;
render_mode unshaded, cull_disabled, blend_mix, depth_draw_always;
` + waterUniforms + spatialDisplayRGB + `
varying highp vec2 canvas_xy;
void vertex(){canvas_xy=VERTEX.xz;}
void fragment(){
 %s
` + waterSurface + `
 ALBEDO=display_rgb(clamp(rgb*visibility,vec3(0.),vec3(1.)));
 float alpha=(water_source_active>0.5?water_source_alpha:%.9e)*coast;
 if(alpha<=0.){discard;}
 ALPHA=alpha;
}`

func plotCameraSurface(src *terrain.Surface) (*terrain.Surface, error) {
	m, ok := src.WaterSource()
	if !ok || m.Plan.Capability != fxcontract.WaterColonization {
		return src, nil
	}
	return src.WithWater(terrain.WaterMaterial{Base: m.Base, Coast: m.Coast, Scale: m.Scale, U: m.U, V: m.V, Alpha: m.Alpha})
}

func (l *Land) plotCameraUV(b *currentWaterUVBinding) *currentWaterUVBinding {
	if b == nil || l.fullWater == nil {
		return b
	}
	v := *b
	v.source.Observation.UV = v.source.Observation.PlotUV
	return &v
}

func (l *Land) samplePlotWater(material nodeRef) error {
	return l.samplePatchWater(material, l.waterUV)
}

func (l *Land) samplePatchWater(material nodeRef, binding *currentWaterUVBinding) error {
	if material == nil {
		return nil
	}
	if binding != nil {
		return l.bindCurrentWaterUVMaterial(material, binding)
	}
	s := scene{w: l.window}
	s.set(material, "set_shader_parameter", "animation_seconds", l.waterClock.waterSeconds)
	return s.err
}

func (l *Land) drawCaptureWater() (err error) {
	m, ok, err := stockWaterSource(l.source)
	if !ok {
		return err
	}
	if l.capture == nil || l.waterClock == nil || l.waterClock.grid == nil {
		return fmt.Errorf("minimap water needs its landscape and camera")
	}
	if err = l.unitViewport(l.viewport[0], l.viewport[1]); err != nil {
		return err
	}
	grid := l.source.Fog().Size()
	p := &plotPatch{}
	defer func() {
		if err != nil {
			p.ground.release(l.window, true)
		}
	}()
	if err = l.drawStockWater(l.source, image.Rect(0, 0, grid.X+1, grid.Y+1), mappedGroundLayer, p, l.waterClock, m); err != nil || p.water == nil {
		return err
	}
	s := scene{w: l.window}
	l.setCaptureAspect(&s, &p.ground)
	if s.err != nil {
		return s.err
	}
	l.captureWater = p
	l.report.Water.Patches = p.waterQuads
	l.report.Water.SuppressedWavePatches = p.suppressed
	l.report.DrawCalls++
	return nil
}

func (l *Land) plotWater(src *terrain.Surface, area image.Rectangle, layer int, p *plotPatch, lit *preparedLight) error {
	if material, ok := src.WaterSource(); ok && material.Plan.Capability == fxcontract.WaterColonization {
		return l.plotFullWater(src, area, layer, p, lit)
	}
	m, ok, e := stockWaterSource(src)
	if !ok {
		return e
	}
	return l.drawStockWater(src, area, layer, p, lit, m)
}

func (l *Land) drawStockWater(src *terrain.Surface, area image.Rectangle, layer int, p *plotPatch, lit *preparedLight, m terrain.WaterMaterial) error {
	w := l.window
	coast, e := w.loadTexture(m.Coast)
	if e != nil {
		return e
	}
	geometry, e := src.SpatialWaterRegion(area, terrain.Atlas{Width: int(coast.info.Width), Height: int(coast.info.Height)})
	if e != nil || len(geometry.Indices) == 0 {
		return e
	}
	elevation, plot := lit.grid.WaterElevation(), lit.grid.PlotSize()
	if layer == mappedGroundLayer || l.waterClock == nil {
		l.waterClock = lit
	}
	p.waterQuads, p.suppressed = geometry.Quads, geometry.SuppressedWavePatches
	g := plotGeometry{point: geometry.Points, uv: geometry.UV, indices: geometry.Indices}
	base, e := w.loadTexture(m.Base)
	if e != nil {
		return e
	}
	size := l.source.Fog().Size()
	vis := fmt.Sprintf("vec2 view_size=vec2(%d.,%d.);const vec3 visibility=vec3(1.);", size.X, size.Y)
	if layer == mappedGroundLayer {
		vis = fmt.Sprintf(waterVisibility, float64(size.X), float64(size.Y))
	}
	if l.capture != nil {
		if e = lit.prepareDepth(w); e != nil {
			return e
		}
		z := lit.waterDepth
		vis += fmt.Sprintf(waterHeightTest, z.Step, z.ZScale, z.Elevation)
	}
	code := fmt.Sprintf(plotWaterShader, vis, elevation, plot, m.U, m.V, m.Scale, m.Alpha)
	code, e = terrainMipProgram(code, "water_base", base.terrainLevels, "uv1", "uv2")
	if e != nil {
		return e
	}
	s := scene{w: w}
	p.ground.parts = append(p.ground.parts, spatialPart{})
	part := &p.ground.parts[len(p.ground.parts)-1]
	part.node = s.add(l.units.port, "MeshInstance3D")
	s.set(part.node, "set_layer_mask", layer)
	if s.err != nil {
		return s.err
	}
	if e = l.uploadPlotMesh(part, g, coast, l.captureSpatialShader(code)); e != nil {
		return e
	}
	if l.capture != nil {
		if e = bindSpatialTexture(part, "land_depth", cachedTexture{ref: lit.depth}); e != nil {
			return e
		}
	}
	for _, u := range []struct {
		name string
		t    cachedTexture
	}{
		{"water_base", base}, {"coast_fade", coast},
	} {
		if e = bindSpatialTexture(part, u.name, u.t); e != nil {
			return e
		}
	}
	if layer == mappedGroundLayer {
		if e = l.bindCanonicalMapFog(part, src); e != nil {
			return e
		}
		if l.report.Water == nil {
			l.report.Water = &WaterReport{ProcessClass: ordinaryWaterClass, Base: base.info, Coast: coast.info, Elevation: elevation}
		}
	}
	s.set(part.material, "set_render_priority", immediateWorldPriority(ordinaryWaterClass))
	if s.err != nil {
		return s.err
	}
	s.set(part.material, "set_shader_parameter", "map_fog_height", float64(elevation/plot))
	p.water = part.material
	if layer == plotGroundLayer {
		return l.samplePatchWater(p.water, l.plotCameraUV(l.waterUV))
	}
	if err := l.samplePlotWater(p.water); err != nil {
		return err
	}
	l.recordWaterSample()
	return nil
}
