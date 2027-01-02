// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

type SceneShaderInputs struct {
	scope nap.CurrentAVReference
	bank  currentNamedShaderInputs
}

func NewSceneShaderInputs(scope nap.CurrentAVReference, camera nap.CurrentCameraReference) (*SceneShaderInputs, error) {
	if scope.IsNull() || camera.IsNull() {
		return nil, errors.New("scene inputs require the imported camera and its scope")
	}
	inputs := &SceneShaderInputs{scope: scope}
	if err := inputs.bank.registerAVPosition(scope, "f3CameraPos", camera.AVReference()); err != nil {
		return nil, err
	}
	if err := inputs.bank.walkPhysical(scope, scope); err != nil {
		return nil, errors.Join(err, inputs.Close())
	}
	return inputs, nil
}

func (s *SceneShaderInputs) Publish(write func(string, uint32, []byte) (bool, error)) error {
	return s.bank.publishPhysical(s.scope, write)
}

func (s *SceneShaderInputs) Close() error {
	if err := s.bank.retirePhysical(s.scope); err != nil {
		return err
	}
	s.bank.retire()
	return nil
}
