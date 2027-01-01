//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "unit_mesh.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"math"
	"unsafe"

	"bonasusx5/internal/silvestris"
	"bonasusx5/internal/terrain"
)

const mappedTerrainPriority = -126

type plotPatch struct {
	cloudGround                            cloudGround
	refs                                   int
	ground                                 spatialFigure
	water                                  nodeRef
	grid                                   []string
	patches, quads, waterQuads, suppressed int
}

func (l *Land) preparePlotPatch(x, y, step int) (int, error) {
	key := image.Pt(x, y)
	if prior := l.plotGround[key]; prior != nil {
		if e := l.samplePatchWater(prior.water, l.plotCameraUV(l.waterUV)); e != nil {
			return 0, e
		}
		prior.refs++
		return prior.ground.report.Triangles, nil
	}
	src, e := plotCameraSurface(l.source.WithCaptureFog())
	if e != nil {
		return 0, e
	}
	model, e := l.buildGroundRegion(src, image.Rect(x, y, x+1, y+1), plotGroundLayer, step)
	if e != nil {
		return 0, e
	}
	if l.plotGround == nil {
		l.plotGround = make(map[image.Point]*plotPatch)
	}
	l.plotGround[key] = model
	return model.ground.report.Triangles, nil
}

func (l *Land) buildGroundRegion(src *terrain.Surface, area image.Rectangle, layer, step int) (_ *plotPatch, err error) {
	w := l.window
	light, e := w.prepareTerrainLight(src)
	if e != nil {
		return nil, e
	}
	plan, e := src.DiffuseRegion(area, func(path string) (terrain.Atlas, error) {
		t, e := w.loadTexture(path)
		return terrain.Atlas{Width: int(t.info.Width), Height: int(t.info.Height)}, e
	})
	if e != nil {
		return nil, e
	}
	p := &plotPatch{refs: 1, patches: plan.Patches, quads: plan.Quads}
	defer func() {
		if err != nil {
			p.ground.release(w, true)
		}
	}()
	for _, batch := range plan.Batches {
		if len(batch.Vertices) == 0 {
			continue
		}
		p.ground.parts = append(p.ground.parts, spatialPart{})
		part := &p.ground.parts[len(p.ground.parts)-1]
		n, e := l.buildPlotDiffuse(part, batch, layer, step, light, l.fullWater != nil && layer == mappedGroundLayer, &p.cloudGround)
		if e != nil {
			return nil, e
		}
		p.ground.report.Triangles += n
		p.grid = append(p.grid, batch.Grid)
		if layer == mappedGroundLayer {
			if e = l.bindSpatialGrid(part, batch.Grid, src.GridMode()); e != nil {
				return nil, e
			}
			l.report.Textures = appendSceneTexture(l.report.Textures, w.terrainTexture(batch.Texture).info)
			if batch.Detail != "" {
				l.report.Details = appendSceneTexture(l.report.Details, w.terrainTexture(batch.Detail).info)
			}
		}
	}
	if e = l.plotWater(src, area, layer, p, light); e != nil {
		return nil, e
	}
	return p, nil
}

func appendSceneTexture(existing []SceneTexture, tex SceneTexture) []SceneTexture {
	for _, v := range existing {
		if v.Path == tex.Path {
			return existing
		}
	}
	return append(existing, tex)
}

func (l *Land) bindSpatialGrid(p *spatialPart, path string, on bool) error {
	p.invalidateWaterGround()
	gridLast := -1.
	if on {
		if path == "" {
			return errors.New("active terrain material has no grid atlas")
		}
		tx, e := l.window.loadTexture(path)
		if e != nil {
			return e
		}
		if tx.terrainLevels > 0 {
			gridLast = float64(tx.terrainLevels - 1)
		}
		if e = bindSpatialTexture(p, "source_grid", tx); e != nil {
			return e
		}
		l.report.GridTextures = appendSceneTexture(l.report.GridTextures, tx.info)
	}
	s := scene{w: l.window}
	s.set(p.material, "set_shader_parameter", "source_grid_last", gridLast)
	s.set(p.material, "set_shader_parameter", "show_grid", on)
	return s.err
}

type plotGeometry struct {
	point, rgb [][3]float32
	uv, light  [][2]float32
	colors     [][4]byte
	indices    []int32
}

func (l *Land) plotGeometry(b terrain.Batch, step int) (plotGeometry, error) {
	var g plotGeometry
	if step != 1 && step != 2 {
		return g, errors.New("invalid source landscape sample step")
	}
	if len(b.Vertices)%4 != 0 {
		return g, errors.New("terrain pass did not describe quads")
	}
	relief, _ := l.source.LightingSource()
	size := relief.PlotSize()
	n := 8 / step
	quads := len(b.Vertices) / 4
	vertices, indices := (n+1)*(n+1), n*n*6
	if quads > math.MaxInt32/indices || quads > math.MaxInt32/vertices {
		return g, errors.New("terrain geometry exceeds native index width")
	}
	g.point = make([][3]float32, 0, quads*vertices)
	g.uv = make([][2]float32, 0, quads*vertices)
	g.indices = make([]int32, 0, quads*indices)
	for i := 0; i < len(b.Vertices); i += 4 {
		a, bx, by := b.Vertices[i], b.Vertices[i+1], b.Vertices[i+3]
		first := len(g.point)
		gx, gy := int((a.X+.5)*16), int((a.Y+.5)*16)
		for j := 0; j <= n; j++ {
			v := float32(j) / float32(n)
			for k := 0; k <= n; k++ {
				u := float32(k) / float32(n)
				x, y := a.X+u*(bx.X-a.X), a.Y+v*(by.Y-a.Y)
				z, inside := relief.LatticeHeight(gx+k*step, gy+j*step)
				if !inside {
					return g, errors.New("diffuse vertex outside source height lattice")
				}
				g.point = append(g.point, [3]float32{x, z / size, y})
				g.uv = append(g.uv, [2]float32{a.U + u*(bx.U-a.U) + v*(by.U-a.U), a.V + u*(bx.V-a.V) + v*(by.V-a.V)})
				if k < n && j < n {
					t := int32(first + j*(n+1) + k)
					g.indices = append(g.indices, t, t+1, t+int32(n)+2, t, t+int32(n)+2, t+int32(n)+1)
				}
			}
		}
	}
	return g, nil
}

const plotLandShader = `shader_type spatial;
render_mode unshaded, cull_disabled, blend_mix, depth_draw_always;
uniform sampler2D albedo_tex : filter_linear_mipmap, repeat_disable;
uniform bool show_grid=false;
uniform float source_grid_last=-1.0;
uniform sampler2D source_grid : filter_linear_mipmap, repeat_disable;
` + mapFogProjectionDeclaration + `uniform sampler2D source_light : filter_linear, repeat_disable;
uniform sampler2D source_detail : filter_linear_mipmap, repeat_enable;
varying highp vec2 light_uv;
varying highp vec2 detail_uv;
varying highp vec2 fog_uv;
void vertex(){
	light_uv = VERTEX.xz * vec2(%.9e,%.9e) + vec2(%.9e,%.9e);
	detail_uv = (VERTEX.xz + vec2(.5)) * vec2(%.9e,%.9e);
	fog_uv=projected_map_fog(VERTEX);
}
%s
` + terrainLOD + `void fragment(){
	vec4 base=show_grid?(source_grid_last<0.?texture(source_grid,UV):
	 textureLod(source_grid,UV,terrain_lod(UV*vec2(textureSize(source_grid,0)),source_grid_last))):texture(albedo_tex,UV);
	%s
	%s
	base.rgb += texture(source_light,light_uv).rgb - vec3(.5);
	%s
	if(base.a<=0.){discard;}
	ALBEDO = display_rgb(clamp(base.rgb * visibility,vec3(0.),vec3(1.)));
	ALPHA = base.a;
}`

func (l *Land) plotMaterial(part *spatialPart, b terrain.Batch, layer, step int, light *preparedLight) (int, error) {
	return l.plotDiffuseMaterial(part, b, layer, step, light, l.fullWater != nil && layer == mappedGroundLayer)
}

func (l *Land) plotDiffuseMaterial(part *spatialPart, b terrain.Batch, layer, step int, light *preparedLight, refractable bool) (int, error) {
	return l.buildPlotDiffuse(part, b, layer, step, light, refractable, nil)
}

func (l *Land) buildPlotDiffuse(part *spatialPart, b terrain.Batch, layer, step int, light *preparedLight, refractable bool, edge *cloudGround) (int, error) {
	g, e := l.plotGeometry(b, step)
	if e != nil || len(g.indices) == 0 {
		return 0, e
	}
	w := l.window
	s := scene{w: w}
	part.node = s.add(l.units.port, "MeshInstance3D")
	s.set(part.node, "set_layer_mask", layer)
	if s.err != nil {
		return 0, s.err
	}
	detail, alpha := "", ""
	var dt cachedTexture
	if b.Detail != "" {
		dt, e = w.loadTexture(b.Detail)
		if e != nil {
			return 0, e
		}
		detail = "base.rgb += texture(source_detail,detail_uv).rgb - vec3(.5);"
	}
	if b.Alpha {

		alpha = "base.a = mix(1.,base.a,visibility.r);"
	}
	a := light.affine
	fogCode := "vec3 visibility=vec3(1.);"
	if layer == mappedGroundLayer {
		fogCode = "vec3 visibility=" + mapFogProjectedRGB + ";"
	}
	code := fmt.Sprintf(plotLandShader, a[0], a[1], a[2], a[3], light.scale[0], light.scale[1], spatialDisplayRGB+dt.samplingTag("source_detail"), fogCode, detail, alpha)
	tex := w.terrainTexture(b.Texture)
	code, e = terrainMipProgram(code, "albedo_tex", tex.terrainLevels, "UV")
	if e != nil {
		return 0, e
	}
	code, e = terrainMipProgram(code, "source_detail", dt.terrainLevels, "detail_uv")
	if e != nil {
		return 0, e
	}
	if refractable {
		code, e = currentSourceClipProgram(code)
		if e != nil {
			return 0, e
		}
	}
	boundary := edge != nil && layer == mappedGroundLayer && !l.source.IsCaptureFog() && g.cloudBoundary(l.source.Fog(), step)
	if boundary {
		code = cloudGroundShader(code, refractable)
	}
	if refractable {
		part.currentColorCode = code
		part.groundVersion = new(waterGroundVersion)
	}
	if e = l.uploadPlotMesh(part, g, tex, code); e != nil {
		return 0, e
	}
	if boundary {
		edge.materials = append(edge.materials, part.material)
	}

	s.set(part.material, "set_render_priority", mappedTerrainPriority)
	s.orderWorldPass(part.node, b.AnchorRank)
	if layer == mappedGroundLayer {
		if e = l.bindCanonicalMapFog(part, l.source); e != nil {
			return 0, e
		}
	}
	if e = bindSpatialTexture(part, "source_light", cachedTexture{ref: light.texture}); e != nil {
		return 0, e
	}
	if dt.ref != nil {
		if e = bindSpatialTexture(part, "source_detail", dt); e != nil {
			return 0, e
		}
		dt.bindSamplingTag(&s, part.material, "source_detail")
	}
	return len(g.indices) / 3, s.err
}

func (l *Land) repeatMaterialPass(src *spatialPart, dst *spatialPart) error {
	if _, err := l.window.spatialPartBindTarget(src); err != nil {
		return err
	}
	var declared nodeRef
	if src.displayTarget.id != 0 {
		s := scene{w: l.window}
		id := s.integer(dst.node, "get_instance_id")
		if s.err != nil {
			return s.err
		}
		if id <= 0 {
			return errors.New("repeated spatial instance has no ObjectDB identity")
		}
		dst.displayTarget, dst.displayInstance, dst.displayPending = src.displayTarget, uint64(id), src.displayPending
		var err error
		declared, err = l.window.spatialPartBindTarget(dst)
		if err != nil {
			return err
		}
	}
	return l.window.copySpatialMaterialPass(src, dst, declared)
}

func (w *Window) validateGroundPass(src, dst *spatialPart) (visible, retained bool, err error) {
	buf := w.borrowSceneCall("", 0)
	defer w.releaseSceneCall(buf)
	var shown *C.int
	var candidate *C.uint64_t
	if silvestris.X2() {
		shown = &buf.visible
		if !dst.displayPending && dst.displayInstance != 0 && dst.sourceDraw.objectID == dst.displayInstance {
			buf.targetID = C.uint64_t(dst.sourceDraw.materialID)
			candidate = &buf.targetID
		}
	}
	if C.x5_unit_mesh_ground_validate_v3(src.mesh, unsafe.Pointer(dst.node), unsafe.Pointer(dst.material), C.int(dst.displayTarget.profile), shown, candidate, &buf.failure) == 0 {
		return false, false, errors.New(C.GoString(&buf.failure.text[0]))
	}
	return shown != nil && *shown != 0, candidate != nil && *candidate != 0, nil
}

func (w *Window) copySpatialMaterialPass(src, dst *spatialPart, declared nodeRef) error {
	var f C.x5_win_error
	mat := C.x5_unit_mesh_material_pass(src.mesh, unsafe.Pointer(dst.node), unsafe.Pointer(declared), &f)
	if mat == nil {
		return errors.New(C.GoString(&f.text[0]))
	}
	dst.material = nodeRef(mat)
	_, err := w.spatialPartBindTarget(dst)
	return err
}

func (l *Land) uploadPlotMesh(part *spatialPart, g plotGeometry, tex cachedTexture, code string) error {
	return l.uploadPlotMeshProgram(part, g, tex, code, nil, C.X5_SPATIAL_PROGRAM_NONE)
}

func (l *Land) uploadPlotMeshSourceDisplay(part *spatialPart, g plotGeometry, emission sourceDisplayOneOneEmission) error {
	if part == nil || part.node == nil || part.mesh != nil || part.material != nil {
		return errors.New("typed ONE/ONE requires a fresh initial mesh material owner")
	}
	code, target, err := emission.materialCode(l, g)
	if err != nil {
		return err
	}
	return l.uploadPlotMeshProgram(part, g, cachedTexture{}, code, target, C.X5_SPATIAL_PROGRAM_ONE_ONE_GREATER)
}
func (l *Land) uploadPlotMeshProgram(part *spatialPart, g plotGeometry, tex cachedTexture, code string, target nodeRef, kind C.int) error {
	w := l.window
	if err := w.checkSpatialMaterialBudget(code); err != nil {
		return err
	}
	shader := C.CString(code)
	defer C.free(unsafe.Pointer(shader))
	var material unsafe.Pointer
	var failure C.x5_win_error
	if kind == C.X5_SPATIAL_PROGRAM_NONE {
		part.mesh = C.x5_unit_mesh_create(w.native, unsafe.Pointer(part.node), nil, tex.ref, shader,
			(*C.float)(unsafe.Pointer(unsafe.SliceData(g.point))), (*C.float)(unsafe.Pointer(unsafe.SliceData(g.uv))),
			(*C.float)(unsafe.Pointer(unsafe.SliceData(g.light))), (*C.float)(unsafe.Pointer(unsafe.SliceData(g.rgb))), nil, nil, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(g.colors))), C.size_t(len(g.point)),
			(*C.int32_t)(unsafe.Pointer(unsafe.SliceData(g.indices))), C.size_t(len(g.indices)), &material, &failure)
	} else {
		part.mesh = C.x5_unit_mesh_create_typed(w.native, unsafe.Pointer(part.node), unsafe.Pointer(target), tex.ref, shader, kind,
			(*C.float)(unsafe.Pointer(unsafe.SliceData(g.point))), (*C.float)(unsafe.Pointer(unsafe.SliceData(g.uv))),
			(*C.float)(unsafe.Pointer(unsafe.SliceData(g.light))), (*C.float)(unsafe.Pointer(unsafe.SliceData(g.rgb))), nil, nil, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(g.colors))), C.size_t(len(g.point)),
			(*C.int32_t)(unsafe.Pointer(unsafe.SliceData(g.indices))), C.size_t(len(g.indices)), &material, &failure)
	}
	if part.mesh == nil {
		return errors.New(C.GoString(&failure.text[0]))
	}
	part.material = nodeRef(material)
	return nil
}
