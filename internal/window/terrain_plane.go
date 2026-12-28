//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"image"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

type terrainPlaneDraws struct {
	spatialOverlay
	layers  []terrain.TerrainPlane
	visible bool
}

func terrainPlaneShader(fog terrain.PlaneFog) string {
	declaration, projection, shade := "", "", ""
	if fog != terrain.PlaneClear {
		declaration = mapSpatialFogDeclaration
		projection = "fog_uv=projected_map_fog(VERTEX);"
		if fog == terrain.PlaneProjected {

			projection = `vec3 eye=INV_VIEW_MATRIX[3].xyz-MODEL_MATRIX[3].xyz;
            vec3 ray=VERTEX-eye;
            fog_uv=projected_map_fog(eye+ray*(-eye.y/ray.y));`
		}
		shade = "c.rgb*=" + mapFogProjectedRGB + ";"
	}
	return `shader_type spatial;
        render_mode unshaded,cull_front,blend_mix,depth_draw_never;
        uniform sampler2D albedo_tex:filter_linear,repeat_enable;
        uniform vec2 texture_shift;
        uniform float plane_alpha;
        ` + spatialDisplayRGB + declaration + `
        void vertex(){UV+=texture_shift;` + projection + `}
        void fragment(){vec4 c=texture(albedo_tex,UV);` + shade + `
            ALBEDO=display_rgb(c.rgb);ALPHA=c.a*plane_alpha;}`
}

func terrainPlaneGeometry(p terrain.TerrainPlane, grid image.Point, plot float32) plotGeometry {

	b := p.Bounds
	g := plotGeometry{indices: []int32{0, 1, 2, 0, 2, 3}}
	for _, xy := range [4][2]float32{{b[0], b[3]}, {b[1], b[3]}, {b[1], b[2]}, {b[0], b[2]}} {
		g.point = append(g.point, [3]float32{float32(grid.X)*.5 + xy[0]/plot, p.Z / plot, float32(grid.Y)*.5 - xy[1]/plot})
		g.uv = append(g.uv, [2]float32{xy[0] * p.UVScale[0], -xy[1] * p.UVScale[1]})
	}
	return g
}

func terrainPlanePriority(class int) int {
	if class == 0 {
		return mappedTerrainPriority - 2
	}
	return immediateWorldPriority(class)
}

const groundFogCoverage = `shader_type spatial;
 render_mode unshaded,cull_disabled,blend_mix,depth_draw_never;
 ` + mapSpatialFogDeclaration + `
 void vertex(){fog_uv=projected_map_fog(VERTEX);}
 void fragment(){
   if(any(greaterThan(` + mapFogProjectedRGB + `,vec3(0.)))){discard;}
   ALBEDO=vec3(0.);ALPHA=1.;
 }`

func groundFogGeometry(grid image.Point) plotGeometry {
	x, y := float32(grid.X), float32(grid.Y)
	return plotGeometry{
		point: [][3]float32{{0, 0, 0}, {x, 0, 0}, {x, 0, y}, {0, 0, y}},
		uv:    make([][2]float32, 4), indices: []int32{0, 1, 2, 0, 2, 3},
	}
}

func (l *Land) buildTerrainPlanes() error {
	if l.mapped == nil || l.source == nil || l.capture != nil {
		return nil
	}
	layers, err := l.source.TerrainPlanes()
	if err != nil || len(layers) == 0 {
		return err
	}
	grid, _ := l.source.LightingSource()
	dst := &l.units.planes
	dst.layers = layers

	count := len(layers)
	if layers[0].Class == 0 {
		count++
	}
	dst.parts = make([]spatialPart, count)
	s := scene{w: l.window}
	upload := func(i, priority int, g plotGeometry, tex cachedTexture, code string, fog bool) error {
		part := &dst.parts[i]
		part.node = s.add(l.units.port, "MeshInstance3D")
		s.set(part.node, "set_layer_mask", l.overlayLayer())
		s.set(part.node, "set_visible", false)
		if s.err != nil {
			return s.err
		}
		if err := l.uploadPlotMesh(part, g, tex, code); err != nil {
			return err
		}
		if fog {
			if err := l.bindCanonicalMapFog(part, l.source); err != nil {
				return err
			}
		}
		s.set(part.material, "set_render_priority", priority)
		s.orderWorldPass(part.node, i)
		if s.err != nil {
			return s.err
		}
		dst.addBounds(overlayMeshBounds(grid.PlotGrid(), g.point))
		return nil
	}
	for i, layer := range layers {
		tex, err := l.window.loadSourceTexture(layer.Texture)
		if err != nil {
			return fmt.Errorf("terrain plane %d texture %q: %w", layer.Index, layer.Texture, err)
		}
		g := terrainPlaneGeometry(layer, grid.PlotGrid(), grid.PlotSize())
		if err := upload(i, terrainPlanePriority(layer.Class), g, tex, terrainPlaneShader(layer.Fog), layer.Fog != terrain.PlaneClear); err != nil {
			return fmt.Errorf("terrain plane %d geometry: %w", layer.Index, err)
		}
		l.report.TerrainPlanes = append(l.report.TerrainPlanes, tex.info)
	}
	if count > len(layers) {
		return upload(len(layers), mappedTerrainPriority, groundFogGeometry(grid.PlotGrid()), cachedTexture{}, groundFogCoverage, true)
	}
	return s.err
}

func (l *Land) retainTerrainPlanes(previous *Land) error {
	dst := &l.units.planes
	if !l.source.SameTerrainPlanes(previous.source) {
		dst.release(l.window, true)
		*dst = terrainPlaneDraws{}
		return l.buildTerrainPlanes()
	}
	if len(dst.layers) == 0 {
		return nil
	}
	l.report.TerrainPlanes = previous.report.TerrainPlanes
	return l.rebindOverlayFog(&dst.spatialOverlay)
}

func (l *Land) drawTerrainPlanes(publication *presentation.UnitFramePublication) error {
	dst := &l.units.planes
	if len(dst.layers) == 0 {
		return nil
	}
	s := scene{w: l.window}
	show := publication.TerrainPlanesVisible
	for i, layer := range dst.layers {
		part := &dst.parts[i]
		if show {
			shift, alpha, err := layer.Frame(publication.EngineTime, float32(publication.Frame.Camera.Eye[2]))
			if err != nil {
				return fmt.Errorf("terrain plane %d: %w", layer.Index, err)
			}
			s.set(part.material, "set_shader_parameter", "texture_shift", vec2{shift[0], shift[1]})
			s.set(part.material, "set_shader_parameter", "plane_alpha", float64(alpha))
		}
	}
	if show != dst.visible {
		for i := range dst.parts {
			s.set(dst.parts[i].node, "set_visible", show)
		}
	}
	for _, image := range dst.images {
		s.set(image.root, "set_visible", show)
	}
	if s.err == nil {
		dst.visible = show
	}
	return s.err
}
