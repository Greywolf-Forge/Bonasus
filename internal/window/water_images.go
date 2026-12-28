//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"image"
	"math"

	"bonasusx5/internal/presentation"
)

func currentWaterDrawIndex(pub *presentation.UnitFramePublication, s *presentation.WaterSelection) (int, error) {
	if s == nil || len(s.Images) <= 1 {
		if _, err := currentWaterRoleImage(s); err != nil {
			return 0, err
		}
		return 0, s.CheckDraws(0)
	}
	if pub == nil || s != pub.Refraction && s != pub.Reflection {
		return 0, errors.New("Water images are not bound to this publication")
	}
	if len(pub.Views) != len(s.Images) {
		return 0, fmt.Errorf("Water images lost the applied camera range at frame %d (ordinary %d, water %d, partial %q)", pub.Frame.Ordinal, len(pub.Views), len(s.Images), pub.Partial)
	}
	radius := s.Images[len(s.Images)-1].Slot
	if radius.X < 0 || radius.Y < 0 || radius.X > 1 || radius.Y > 1 || (2*radius.X+1)*(2*radius.Y+1) != len(s.Images) {
		return 0, errors.New("Water images have an incomplete wrap range")
	}
	center := len(s.Images) / 2
	for i := range s.Images {
		im := &s.Images[i]
		expected := s.View.Camera
		ordinary := pub.Frame.Camera
		for axis := range 2 {
			v := im.Camera.Eye[axis]
			if math.IsInf(v, 0) || v != float64(float32(v)) {
				return 0, errors.New("Water wrap lost its actual binary32 eye")
			}
			expected.Eye[axis] = v
			ordinary.Eye[axis] = v
		}
		slot := image.Pt(i/(2*radius.Y+1)-radius.X, i%(2*radius.Y+1)-radius.Y)
		if im.Slot != slot || im.Camera != expected || pub.Views[i] != ordinary {
			return 0, errors.New("Water wrap changed the reached slot order or role camera")
		}
		if err := s.CheckDraws(i); err != nil {
			return 0, err
		}
		if _, err := waterImageSpace(s, im); err != nil {
			return 0, err
		}
	}
	return center, nil
}

func waterImageSpace(s *presentation.WaterSelection, im *presentation.WaterSelectionImage) (currentDrawSpace, error) {
	space := currentSourceDrawSpace()
	space.shift = cameraImageShift(s.View.Camera, im.Camera, 1)
	if space.shift != (vec3{}) && (s.View.ClipPlane[0] != 0 || s.View.ClipPlane[1] != 0) {
		return currentDrawSpace{}, errors.New("translated Water image requires a horizontal plane")
	}
	_, err := space.checkedTextureFrame()
	return space, err
}

func (l *Land) visitWaterDiffuse(pub *presentation.UnitFramePublication, selection *presentation.WaterSelection, visit func(int, *spatialPart, vec3, vec3) error) error {
	if err := l.currentUnitFrameLandscapeAdmission(pub.Frame); err != nil {
		return err
	}
	h, _ := l.source.LightingSource()
	size, plot := h.PlotGrid(), h.PlotSize()
	pos, scale, err := waterGroundPlacement(size, plot)
	if err != nil {
		return err
	}
	floor, ceiling := h.CaptureHeightRange()
	next := 0
	fringe := len(selection.Images) > 1 && len(l.mapped.areas) != 0 && groundPanEnabled(pub.Frame.Camera)
	for i := range selection.Images {
		camera := selection.Images[i].Camera
		visible, placed := imageAnchors(camera, size, float64(plot), float64(floor), float64(ceiling), fringe)
		if placed.Empty() {
			continue
		}
		place := pos
		if len(selection.Images) > 1 {

			area := groundImageArea{regionKeys(placed), cameraImageShift(pub.Frame.Camera, camera, float64(plot))}
			if next >= len(l.mapped.areas) || l.mapped.areas[next] != area {
				return errors.New("Water wrap differs from the mapped terrain footprint")
			}
			next++
			if visible.Empty() {
				continue
			}
			space, e := waterImageSpace(selection, &selection.Images[i])
			if e != nil {
				return e
			}
			shift := space.shift
			place.X += shift.X
			place.Z += shift.Z
			if math.IsInf(float64(place.X), 0) || math.IsInf(float64(place.Z), 0) {
				return errors.New("Water wrap exceeds finite target coordinates")
			}
		}
		keys := regionKeys(visible)
		for y := keys.Min.Y; y < keys.Max.Y; y++ {
			for x := keys.Min.X; x < keys.Max.X; x++ {
				region := l.mapped.chunks[image.Pt(x, y)]
				diffuse, _, e := region.groundParts()
				if e != nil {
					return e
				}
				if len(selection.Images) == 1 && (region.shift != (vec3{}) || len(region.copies) != 0) {
					return errors.New("Water single image differs from the mapped placement")
				}
				for j := range diffuse {
					if e = visit(i, &diffuse[j], place, scale); e != nil {
						return e
					}
				}
			}
		}
	}
	if len(selection.Images) > 1 && next != len(l.mapped.areas) {
		return errors.New("Water wrap lost a mapped terrain footprint")
	}
	return nil
}
