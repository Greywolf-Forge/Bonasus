// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *CurrentTree) NewCamera() (CurrentCameraReference, error) {
	_, n, err := s.newCamera(false)
	if err != nil {
		return CurrentCameraReference{}, err
	}
	return CurrentCameraReference{av: CurrentAVReference{node: n}}, nil
}

func (s *CurrentTree) newCamera(embedded bool) (int, *plotCurrentAV, error) {
	if s == nil || s.observation || s.effects == nil || s.effects.next.Load() < 1 {
		return -1, nil, unsupportedCurrent("Camera construction requires its live process-bound tree")
	}
	n := newCurrentAV(s.effects.ConstructionProfile())
	initializeCurrentAVLifetime(n)
	n.effectLifetime.embeddedStorage = embedded
	n.nameOwner = currentNameOwner{manager: s.effects.currentNames()}
	n.effectLifetime.namespace = s
	n.extras = currentExtraList{physical: true}
	n.unitProperties = &currentUnitProperties{physical: true, linked: true}
	n.record = &NIFRecordRange{Type: "NiCamera"}
	n.initCurrentCamera()
	id := len(s.nodes)
	s.nodes = append(s.nodes, n)
	return id, n, nil
}

func (n *plotCurrentAV) initCurrentCamera() {
	value := newCurrentCameraState(rawPlotTransform(n.world))
	n.camera = &value
	n.updateCurrentCameraBound()
}

func (n *plotCurrentAV) updateCurrentCameraBound() {
	n.bound.Center = n.world.Translation
}

func (s *CurrentTree) CurrentCamera(object int) (CurrentCameraState, error) {
	if s == nil || !s.valid(object) {
		return CurrentCameraState{}, errors.New("invalid CURRENT camera object")
	}
	n := s.nodes[object]
	if n.replaced || n.record == nil || n.record.Type != "NiCamera" || n.camera == nil {
		return CurrentCameraState{}, errors.New("CURRENT object has no retained Camera payload")
	}
	return *n.camera, nil
}
