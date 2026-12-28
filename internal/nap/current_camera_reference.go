// SPDX-License-Identifier: MIT
package nap

import "bonasusx5/internal/lsystem"

type CurrentCameraReference struct{ av CurrentAVReference }

func (r CurrentCameraReference) IsNull() bool                    { return r.av.IsNull() }
func (r CurrentCameraReference) AVReference() CurrentAVReference { return r.av }

func (s *CurrentTree) CameraReference(object int) (CurrentCameraReference, error) {
	av, err := s.AVReference(object)
	if err != nil {
		return CurrentCameraReference{}, err
	}
	r := CurrentCameraReference{av: av}
	if _, _, _, err := r.live(); err != nil {
		return CurrentCameraReference{}, err
	}
	return r, nil
}

func (r CurrentCameraReference) live() (*CurrentTree, int, *plotCurrentAV, error) {
	tree, object, err := r.av.Resolve()
	if err != nil {
		return nil, -1, nil, err
	}
	n := r.av.node
	if tree.observation || n.effectLifetime == nil || n.effectLifetime.terminal ||
		n.effectLifetime.retired || n.record.Type != "NiCamera" || n.camera == nil {
		return nil, -1, nil, unsupportedCurrent("Camera reference requires its live physical Camera")
	}
	return tree, object, n, nil
}

func (r CurrentCameraReference) State() (CurrentCameraState, error) {
	_, _, n, err := r.live()
	if err != nil {
		return CurrentCameraState{}, err
	}
	return *n.camera, nil
}

func (r CurrentCameraReference) Local() (lsystem.DefinitionTransform, error) {
	_, _, n, err := r.live()
	if err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	return n.local, nil
}

func (r CurrentCameraReference) SetLocal(translation [3]float32, rotation [9]float32) error {
	_, _, n, err := r.live()
	if err != nil {
		return err
	}
	n.local.Translation = translation
	n.local.Rotation = rotation
	return nil
}

func (r CurrentCameraReference) World() (lsystem.DefinitionTransform, error) {
	_, _, n, err := r.live()
	if err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	return n.world, nil
}

func (r CurrentCameraReference) SetFrustum(frustum [6]float32, orthographic bool) error {
	_, _, n, err := r.live()
	if err != nil {
		return err
	}
	return setCurrentCameraFrustum(n.camera, frustum, orthographic)
}

func (r CurrentCameraReference) SetViewport(viewport [4]float32) error {
	_, _, n, err := r.live()
	if err != nil {
		return err
	}
	n.camera.Viewport = viewport
	return nil
}

func (r CurrentCameraReference) Update(time float32, controllers bool) error {
	tree, object, n, err := r.live()
	if err != nil {
		return err
	}
	return updateCurrentAVFull(tree, object, n, time, controllers)
}
