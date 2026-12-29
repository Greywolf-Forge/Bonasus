// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/presentation"
)

type entitySpatialFrameState struct {
	views           []presentation.WorldFrame
	draws           []entitySpatialDrawRecord[presentation.EntitySpatialModel]
	currentView     int
	retainSelection bool
}

func (s *entitySpatialFrameState) retire() {
	clear(s.views)
	clear(s.draws)
	s.views, s.draws = nil, nil
	s.currentView = 0
}

type spatialPan struct {
	travel   [2]float32
	trail    [2]float32
	include  func(presentation.EntitySpatialModel) bool
	excluded *presentation.SpatialExclusions
}

func (s *entitySpatialFrameState) dispatch(
	owner *presentation.EntitySpatialOwner,
	pan spatialPan,
	readImages func() ([]presentation.WorldFrame, error),
	readDelta func() (float32, error),
	calls entitySpatialFrameCalls[presentation.EntitySpatialModel],
	draw func(entitySpatialDrawRecord[presentation.EntitySpatialModel]) error,
) error {
	if s == nil || owner == nil {
		return errors.New("spatial dispatch has no engine owner")
	}
	if !s.retainSelection {
		owner.ClearSelection()
		clear(s.draws)
		s.draws = s.draws[:0]
	}
	if readImages == nil {
		return errors.New("terrain camera images are missing")
	}
	images, err := readImages()
	if err != nil {
		return err
	}
	for index, camera := range images {

		if index == len(s.views) {
			s.views = append(s.views, camera)
		} else {
			s.views[index] = camera
		}
		s.currentView = index

		if s.retainSelection {
			continue
		}
		planes, err := camera.EntitySpatialPlanes()
		if err != nil {
			return err
		}
		excluded := pan.excluded
		if len(images) != 1 {
			excluded = nil
		}
		fresh, _, err := owner.SelectPanObserved(planes, pan.travel, pan.trail, pan.include, excluded)
		if err != nil {
			return err
		}

		if readDelta == nil {
			return errors.New("frame time query is missing")
		}
		delta, err := readDelta()
		if err != nil {
			return err
		}
		eye := [3]float32{float32(camera.Eye[0]), float32(camera.Eye[1]), float32(camera.Eye[2])}
		for _, entry := range fresh {
			if entry == nil {
				return errors.New("spatial entry is null")
			}
			model := entry.Model()
			if model == nil {
				continue
			}
			s.draws, err = appendEntitySpatialPose(s.draws, model, index, eye, delta, calls)
			if err != nil {

				if err = calls.refused(model, "POSE", err); err != nil {
					return err
				}
			}
		}
	}

	clear(s.views[len(images):])
	s.views = s.views[:len(images)]
	if err := orderEntitySpatialDrawRecords(s.draws); err != nil {
		return err
	}
	return drawEntitySpatialRecords(s.draws, draw)
}
