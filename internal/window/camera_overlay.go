//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type cameraOverlayDraws struct {
	source   *presentation.CameraOverlays
	root     nodeRef
	figure   spatialFigure
	textures []SceneTexture
	visible  bool
}

func (v *cameraOverlayDraws) drop(w *Window) {
	v.figure.release(w, false)
	if v.root != nil {
		C.x5_scene_destroy(w.native, unsafe.Pointer(v.root))
	}
	*v = cameraOverlayDraws{}
}

func cameraOverlayShader(additive bool) string {

	mode, output := "blend_mix", "ALBEDO=display_rgb(source.rgb);ALPHA=source.a;"
	if additive {
		mode, output = "blend_premul_alpha", "ALBEDO=source.rgb;ALBEDO=display_rgb(ALBEDO);ALPHA=0.;"
	}
	return "shader_type spatial;render_mode unshaded,cull_disabled,depth_draw_never,depth_test_disabled," + mode + ";\n" +
		"uniform sampler2D albedo_tex:filter_linear,repeat_disable;\n" + spatialDisplayRGB +
		fmt.Sprintf("void vertex(){POSITION=(CAMERA_VISIBLE_LAYERS & %du)!=0u ? vec4(VERTEX.x,-VERTEX.y,0.,1.) : vec4(2.,2.,2.,1.);}", cameraOverlayLayer) +
		"void fragment(){vec4 source=texture(albedo_tex,UV);" + output + "}"
}

func (l *Land) uploadCameraOverlay(part *spatialPart, quad plotGeometry, texture cachedTexture, additive bool) error {
	code := cameraOverlayShader(additive)
	if !additive || l.units.sourceDisplayProfile != sourceDisplayMIXTypedADD {
		return l.uploadPlotMesh(part, quad, texture, code)
	}

	if err := checkSpatialWeightedCode(code, &nap.NIFAlphaPropertyRaw{Flags: 1}); err != nil {
		return err
	}
	return l.uploadPlotMeshProgram(part, quad, texture, code, l.units.port, C.X5_SPATIAL_PROGRAM_WEIGHTED)
}

func (l *Land) buildCameraOverlays(src *presentation.CameraOverlays, visible bool) (out cameraOverlayDraws, err error) {
	if src == nil {
		return out, nil
	}
	s := scene{w: l.window}
	out.source, out.visible = src, visible
	out.root = s.add(l.units.port, "Node3D")
	defer func() {
		if err != nil {
			out.drop(l.window)
		}
	}()
	s.set(out.root, "set_visible", visible)
	if s.err != nil {
		return out, s.err
	}
	quad := screenQuad()
	for _, layer := range src.Layers {

		tex, e := l.window.readTexture(layer.Texture, true)
		if e != nil {
			return out, e
		}
		out.figure.parts = append(out.figure.parts, spatialPart{node: s.add(out.root, "MeshInstance3D")})
		part := &out.figure.parts[len(out.figure.parts)-1]
		s.set(part.node, "set_layer_mask", cameraOverlayLayer)
		s.set(part.node, "set_cast_shadows_setting", 0)
		if s.err != nil {
			return out, s.err
		}
		if e = l.uploadCameraOverlay(part, quad, tex, layer.Additive); e != nil {
			return out, e
		}

		var failure C.x5_win_error
		if C.x5_screen_space_mesh(part.mesh, unsafe.Pointer(part.node), &failure) == 0 {
			return out, errors.New(C.GoString(&failure.text[0]))
		}
		s.set(part.material, "set_render_priority", immediateWorldPriority(18))
		s.orderWorldPass(part.node, layer.Index)
		if s.err != nil {
			return out, s.err
		}
		out.textures = append(out.textures, tex.info)
	}
	return out, nil
}

func (l *Land) DrawCameraOverlays(src *presentation.CameraOverlays, mask presentation.RenderMask) error {
	if l.mapped == nil || l.capture != nil {
		return nil
	}
	if l.units == nil {
		if src == nil {
			return nil
		}
		return errors.New("mapped camera overlays require the ordinary viewport")
	}
	v := &l.units.overlays
	s := scene{w: l.window}
	visible := mask.Shows(presentation.RenderCameraOverlay)
	if v.source != src {
		next, err := l.buildCameraOverlays(src, visible)
		if err != nil {
			return err
		}
		v.drop(l.window)
		*v = next
	}
	if v.root != nil && v.visible != visible {
		s.set(v.root, "set_visible", visible)
		if s.err != nil {
			return s.err
		}
		v.visible = visible
	}
	if visible {
		l.report.CameraOverlays = v.textures
	} else {
		l.report.CameraOverlays = nil
	}
	return nil
}

func screenQuad() plotGeometry {
	return plotGeometry{
		point:   [][3]float32{{-1, -1, 0}, {1, -1, 0}, {1, 1, 0}, {-1, 1, 0}},
		uv:      [][2]float32{{0, 1}, {1, 1}, {1, 0}, {0, 0}},
		indices: []int32{0, 1, 2, 0, 2, 3},
	}
}
