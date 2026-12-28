// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type unitFrameState struct {
	*detailManager
	globeEnabled                        bool
	spatialVisibilityDD                 byte
	activeFrame                         *presentation.UnitFrame
	glowProcess                         *float32
	initialized, freezeScreen, previous bool
	incarnation                         uint32
	ordinal                             uint64

	cameraRequestIncarnation uint32
	cameraRequestFrontier    uint64
	scrollStep               mainScrollStep

	menuActive                        bool
	frameDelta, frameTotal, timeScale float32
	frameInverse                      float32
	frameInverseKnown                 bool
}

type mainScrollStep struct {
	camera           *presentation.OrdinaryZoom
	incarnation      uint32
	ordinal, request uint64
	seconds          float32
	lens             *presentation.MainLensSamples
}

func (s *unitFrameState) takeScrollStep(camera *presentation.OrdinaryZoom) mainScrollStep {
	step := s.scrollStep
	s.scrollStep = mainScrollStep{}
	if step.camera == camera && step.incarnation == s.incarnation && step.ordinal == s.ordinal &&
		step.request == s.cameraRequestFrontier {
		return step
	}
	return mainScrollStep{}
}

func newUnitFrameState() unitFrameState {
	return unitFrameState{detailManager: newDetailManager(), globeEnabled: true, spatialVisibilityDD: 1, initialized: true, timeScale: 1}
}

func (s *unitFrameState) readPresentationScale(network bool) float32 {
	if network {
		return 1
	}
	return s.timeScale
}

func (s *unitFrameState) beginPresentationFrame(incarnation uint32, ordinal uint64, delta float32, readScale func() (float32, error)) (bool, error) {
	expected := uint64(1)
	if s.incarnation == incarnation {
		expected = s.ordinal + 1
	}
	if ordinal == 0 || ordinal != expected {
		return false, errors.New("Unit presentation FIFO skipped or repeated a frame")
	}
	scale, err := readScale()
	if err != nil {
		return false, err
	}
	return s.beginSourceFrame(delta, scale)
}

func (s *unitFrameState) beginSourceFrame(delta, scale float32) (bool, error) {
	if !s.initialized || math.IsNaN(float64(delta)) || math.IsInf(float64(delta), 0) || delta < 0 ||
		math.IsNaN(float64(scale)) || math.IsInf(float64(scale), 0) {
		return false, errors.New("invalid source Host frame delta or scale")
	}
	scaled := float32(pc24.Mul(float64(delta), float64(scale)))
	if math.IsNaN(float64(scaled)) || math.IsInf(float64(scaled), 0) {
		return false, errors.New("source Host scaled frame exceeds finite admission")
	}
	if s.menuActive {
		return false, nil
	}
	s.frameDelta = scaled
	total := float32(pc24.Add(float64(scaled), float64(s.frameTotal)))
	if math.IsNaN(float64(total)) || math.IsInf(float64(total), 0) {
		return false, errors.New("source Host cumulative frame exceeds finite admission")
	}
	s.frameTotal = total
	return true, nil
}

func (s *unitFrameState) publishFrameInverse() {

	s.frameInverse = float32(pc24.Div(1, float64(s.frameDelta)))
	s.frameInverseKnown = true
}
