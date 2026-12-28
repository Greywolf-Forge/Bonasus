//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"unsafe"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (l *Land) appendCurrentUnitParent(pass *currentUnitDrawPass, draw *presentation.UnitCurrentParentDraw, camera presentation.WorldFrame, shift vec3, plotSize float32) (bool, error) {
	if pass == nil || pass.figure == nil || pass.figure.current == nil || !pass.report.Parent {
		return false, errors.New("Parent draw lacks its physical immutable CURRENT root")
	}
	if err := draw.ValidateProjection(); err != nil {
		return false, err
	}
	objects := draw.Geometry
	var frozen nap.CurrentGeneratedColorDraw
	if packet := draw.Packet; packet != nil {
		if packet.Camera() != camera {
			return false, errors.New("Parent packet lost its exact immutable retained camera")
		}
		observation := packet.Observation()
		if observation == nil {
			return true, nil
		}
		var err error
		frozen, err = observation.Draw()
		if err != nil {
			return parentDrawFailure(pass, err)
		}
		if err = currentUnitParentObservationDrawBorrows(observation); err != nil {
			return parentDrawFailure(pass, err)
		}
		objects = []int{packet.Geometry()}
	}
	eye := nap.NIFVec3{X: float32(camera.Eye[0]), Y: float32(camera.Eye[1]), Z: float32(camera.Eye[2])}
	var basis nap.NIFMatrix3Raw
	for column, vector := range [3][3]float64{camera.Forward, camera.Up, camera.Right} {
		for row := range 3 {
			basis[3*row+column] = float32(vector[row])
		}
	}
	f := pass.figure
	for _, object := range objects {
		projection := frozen
		var err error
		if draw.Packet == nil {
			projection, err = draw.Tree.GeneratedColorDraw(draw.Root, object, eye, basis)
			if err != nil {
				return parentDrawFailure(pass, err)
			}
		}
		key := currentUnitGeometry{parentRole: draw.Role, object: uint32(object)}
		if pass.reached == len(f.parts) {
			f.parts = append(f.parts, spatialPart{})
			f.current.geometry = append(f.current.geometry, key)
		} else if f.current.geometry[pass.reached] != key {
			l.releaseCurrentUnitPart(&f.parts[pass.reached])
			f.current.geometry[pass.reached] = key
		}
		part := &f.parts[pass.reached]
		if err = l.bindCurrentParentColor(part, &projection, draw.RenderClass, plotSize, shift); err != nil {
			return parentDrawFailure(pass, err)
		}
		pass.completeBodyMaterial(&projection.Shape)
		pass.reached++
		pass.report.Shapes++
		pass.report.Triangles += len(projection.Indices) / 3
	}
	for _, view := range draw.Views {
		if pass.attempt != nil {
			pass.attempt.FailureViewSource = view.Source
		}
		err := visitCurrentParentOverlay(draw, view, func(item nap.CurrentDrawObject) error {
			return l.appendCurrentOrdinaryDrawObject(pass, draw.Tree, item, draw.RenderClass, camera, shift, plotSize)
		})
		if err != nil {
			return parentDrawFailure(pass, fmt.Errorf("Parent overlay %s: %w", view.Source, err))
		}
	}
	return true, nil
}

func visitCurrentParentOverlay(draw *presentation.UnitCurrentParentDraw, view presentation.UnitCurrentView, visit func(nap.CurrentDrawObject) error) error {
	if view.Tree != draw.Tree || view.View.Root != draw.Root || view.View.Space != -1 {
		return errors.New("Parent overlay changed its physical draw namespace")
	}
	if draw.Role == presentation.UnitCurrentParentModel || !view.Cull.IsZero() {
		return errors.New("unexpected Parent overlay projection")
	}
	return draw.Tree.VisitCurrentDrawObjects(draw.Root, visit)
}

func parentDrawFailure(pass *currentUnitDrawPass, err error) (bool, error) {
	var unsupported *nap.UnsupportedCurrent
	if !errors.As(err, &unsupported) {
		return false, err
	}
	pass.report.Partial = append(pass.report.Partial, err.Error())
	return false, nil
}

func currentParentColorShader(shape *nap.RestShape) (string, error) {
	raster, err := spatialBodyRaster(shape, false)
	if err != nil {
		return "", err
	}
	mode, output, err := spatialBlend(shape.Alpha)
	if err != nil {
		return "", err
	}
	cut := ""
	if shape.Alpha != nil {
		cut = spatialAlphaCut(shape.Alpha)
	}
	return "shader_type spatial;render_mode unshaded," + raster + "," + mode + ";" +
		blendProgram(mode) + "varying vec4 source_color0;void vertex(){source_color0=CUSTOM3;}" +
		"void fragment(){float alpha=source_color0.a;" + cut + "ALBEDO=source_color0.rgb;" + output + "}", nil
}

func (l *Land) bindCurrentParentColor(part *spatialPart, draw *nap.CurrentGeneratedColorDraw, class int32, plotSize float32, shift vec3) error {
	shape := &draw.Shape
	code, err := currentParentColorShader(shape)
	if err != nil {
		return err
	}
	if part.mesh != nil && (len(part.points) != len(draw.Positions) || !slices.Equal(part.indices, draw.Indices) || part.bodyClass != int(class) || part.currentColorCode != code) {
		l.releaseCurrentUnitPart(part)
	}
	if len(part.points) != len(draw.Positions) {
		part.points = make([][3]float32, len(draw.Positions))
		part.colors = make([][4]byte, len(draw.Positions))
	}
	for index, point := range draw.Positions {
		part.points[index] = [3]float32{point.X, point.Z, -point.Y}
		for _, value := range part.points[index] {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				return errors.New("generated Parent draw has a nonfinite vertex")
			}
		}
		part.colors[index] = packedCityColor(draw.Colors[index])
	}
	part.indices, part.renderLayer, part.bodyClass = draw.Indices, plotUnitLayer, int(class)
	if part.mesh == nil {
		l.window.untrackedLightWrite("generated Parent publication is outside the tracked CURRENT light bind")
		if err = l.createSpatialPartUnder(l.units.figureRoot, shape, part, cachedTexture{}, code, -1); err != nil {
			return err
		}
		part.currentColorCode = code
	} else {
		var failure C.x5_win_error
		l.window.untrackedLightWrite("generated Parent publication is outside the tracked CURRENT light bind")
		if C.x5_unit_mesh_deformed_update(part.mesh, (*C.float)(unsafe.Pointer(unsafe.SliceData(part.points))), nil, nil, nil, nil, nil, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(part.colors))), C.size_t(len(part.points)), &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
	}
	if err = l.publishCurrentUnitTransformInView(part, draw.Transform, plotSize, shift); err != nil {
		return err
	}
	s := scene{w: l.window}
	s.set(part.node, "set_visible", true)
	part.visible = s.err == nil
	return s.err
}
