// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"image"

	"bonasusx5/internal/minimap"
	"bonasusx5/internal/nap"
)

type minimapCameraState struct {
	changed bool

	axis0, axis4      uint32
	depth8            float32
	rect4C            ffontCompanionRectangle
	rectFlags5C       [4]byte
	initialWordsKnown bool

	source60 [4]nap.CurrentSourceTextureSlot

	layers70 [4]nap.CurrentAVSlot
	mode80   int32

	lines88        [9]minimapIndicatorLink
	shapesB0       [2]minimapIndicatorLink
	indicatorBirth *minimapIndicatorBirthCall
}

func newMinimapCameraState() *minimapCameraState {

	return &minimapCameraState{changed: true, initialWordsKnown: true}
}

type MinimapCameraMain struct {
	Absent     bool
	Changed125 bool
	Corners    func() ([4][3]float32, error)
}

func (o *Owner) BindMinimapCameraMain(borrow func() (MinimapCameraMain, error)) {
	o.minimapCameraMain = borrow
}

func (o *Owner) minimapCameraCorners(m Minimap) ([4][3]float32, bool, error) {
	var empty [4][3]float32
	if m.surface == nil || m.camera == nil {
		return empty, false, errors.New("minimap camera prefix has no physical child")
	}
	if o.minimapCameraMain == nil {
		return empty, false, errors.New("minimap camera prefix has no actual Main borrower")
	}
	main, err := o.minimapCameraMain()
	if err != nil {
		return empty, false, err
	}

	if main.Absent || (!main.Changed125 && !m.camera.changed) {
		return empty, false, nil
	}

	m.camera.changed = false
	if main.Corners == nil {
		return empty, true, errors.New("minimap captured Main has no actual corner queries")
	}
	points, err := main.Corners()
	return points, true, err
}

func (o *Owner) BindMinimapWorld(selection func() (image.Point, bool, error), landscape func() (minimap.Projection, error)) {
	o.minimapSelection, o.minimapLandscape = selection, landscape
}

func (o *Owner) advanceMinimap(m Minimap, seconds float32) error {
	target := m.surface
	if target.Flashing() || m.External || m.Mode == 2 || m.Mode == 3 {
		if err := o.minimapWriter(target).UpdateFlashes(seconds); err != nil {
			return err
		}
	}
	if m.External || m.Mode == 2 || m.Mode == 3 || o.minimapSelection == nil {
		return nil
	}
	selected, present, err := o.minimapSelection()
	if err != nil {
		return err
	}
	if present || target.Flashing() {
		if err = o.minimapWriter(target).SelectPlot(selected, present); err != nil {
			return err
		}
	}
	points, changed, err := o.minimapCameraCorners(m)
	if err != nil || !changed {
		return err
	}
	if o.minimapLandscape == nil {
		return errors.New("live minimap has no landscape projection")
	}
	projection, err := o.minimapLandscape()
	if err != nil {
		return err
	}
	return o.minimapWriter(target).SetViewport(points, projection)
}
