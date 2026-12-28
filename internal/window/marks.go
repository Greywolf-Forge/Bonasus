//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "lighting.h"
*/
import "C"

import (
	"errors"
	"math"
	"strings"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

type MarkMaterialReport struct {
	Texture    SceneTexture
	Quads      int
	MinZ, MaxZ float32
}
type MarksReport struct{ Plots, Borders *MarkMaterialReport }

const spatialMark = `uniform sampler2D albedo_tex: filter_linear, repeat_disable;
varying vec4 tint;
void vertex(){ tint=CUSTOM3; }
` + spatialDisplayRGB

func markMaterial(area, underFeatures bool) (shader string, priority int) {
	priority, depth, cut := 2*17, "depth_draw_always", "if(c.a<=0.)discard;"
	var decl, shade string
	vertex := spatialMark
	if area {
		priority, depth, cut = 2*17+1, "depth_draw_never", ""
		if underFeatures {
			priority = 2*10 + 1
		}
		decl = mapFogProjectionDeclaration + "varying highp vec2 fog_uv;\n"
		vertex = strings.Replace(vertex, "tint=CUSTOM3;", "tint=CUSTOM3;fog_uv=projected_map_fog(VERTEX);", 1)
		shade = "c.rgb*=" + mapFogProjectedRGB + ";"
	}
	return "shader_type spatial;render_mode unshaded,cull_disabled,blend_mix,depth_test_disabled," + depth + ";" + decl + vertex + "void fragment(){vec4 c=texture(albedo_tex,UV)*tint;" + cut + shade + "ALBEDO=display_rgb(c.rgb);ALPHA=c.a;}", priority
}

func releaseCanvasDraws(draws []*C.x5_canvas_world) error {
	var err error
	var failure C.x5_win_error
	for _, draw := range draws {
		if C.x5_canvas_end(draw, &failure) == 0 {
			err = errors.Join(err, errors.New(C.GoString(&failure.text[0])))
		}
	}
	return err
}

func markGeometry(quads []terrain.MarkQuad, plotSize float32) plotGeometry {
	g := plotGeometry{point: make([][3]float32, 0, 4*len(quads)), uv: make([][2]float32, 0, 4*len(quads)), colors: make([][4]byte, 0, 4*len(quads)), indices: make([]int32, 0, 6*len(quads))}
	for _, q := range quads {
		first := int32(len(g.point))
		color := packedCityColor(nap.NIFVec4{X: q.RGBA[0], Y: q.RGBA[1], Z: q.RGBA[2], W: q.RGBA[3]})
		for j, v := range q.Vertices {
			g.point = append(g.point, [3]float32{v.X, q.Z[j] / plotSize, v.Y})
			g.uv = append(g.uv, [2]float32{v.U, v.V})
			g.colors = append(g.colors, color)
		}
		g.indices = append(g.indices, first, first+1, first+2, first, first+2, first+3)
	}
	return g
}

func (l *Land) drawMarks(world *terrain.Surface) (err error) {
	plots, borders := world.MarkFiles()
	var fresh spatialFigure
	defer func() {
		if err != nil {
			fresh.release(l.window, true)
		}
	}()
	var report *MarksReport
	if plots != "" || borders != "" {
		report = new(MarksReport)
	}
	for family, file := range []string{plots, borders} {
		if file == "" {
			continue
		}
		texture, e := l.window.loadSourceTexture(file)
		if e != nil {
			return e
		}
		quads, e := world.PlanMarks(family == 1, terrain.Atlas{Width: int(texture.info.Width), Height: int(texture.info.Height)})
		if e != nil {
			return e
		}
		if len(quads) == 0 {
			continue
		}
		if e = l.unitViewport(l.viewport[0], l.viewport[1]); e != nil {
			return e
		}
		relief, _ := world.LightingSource()
		m := &MarkMaterialReport{Texture: texture.info, Quads: len(quads), MinZ: quads[0].Z[0], MaxZ: quads[0].Z[0]}
		if family == 1 {
			report.Borders = m
			_, e = l.prepareMapFog(world)
			if e != nil {
				return e
			}
		} else {
			report.Plots = m
		}
		shader, priority := markMaterial(family == 1, world.AreaUnderFeatures())
		for _, q := range quads {
			for _, z := range q.Z {
				m.MinZ = min(m.MinZ, z)
				m.MaxZ = max(m.MaxZ, z)
			}
		}

		for len(quads) > 0 {
			n := min(len(quads), math.MaxInt32/16)
			g := markGeometry(quads[:n], relief.PlotSize())
			fresh.parts = append(fresh.parts, spatialPart{})
			part := &fresh.parts[len(fresh.parts)-1]
			s := scene{w: l.window}
			part.node = s.add(l.units.port, "MeshInstance3D")
			s.set(part.node, "set_layer_mask", mappedGroundLayer)
			if s.err != nil {
				return s.err
			}
			if e = l.uploadPlotMesh(part, g, texture, shader); e != nil {
				return e
			}
			if family == 1 {
				if e = l.bindCanonicalMapFog(part, world); e != nil {
					return e
				}
			}
			s.set(part.material, "set_render_priority", priority)
			if s.err != nil {
				return s.err
			}
			quads = quads[n:]
		}
		l.units.minY = min(l.units.minY, m.MinZ/relief.PlotSize())
		l.units.maxY = max(l.units.maxY, m.MaxZ/relief.PlotSize())
	}

	if l.units != nil {
		l.units.marks.release(l.window, true)
		l.units.marks = fresh
	}
	l.report.DrawCalls += len(fresh.parts) - l.markBatches
	l.markBatches = len(fresh.parts)
	l.report.Marks = report
	return nil
}
