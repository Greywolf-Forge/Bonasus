// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *CurrentTree) textureEffectPayload(object int) (*currentTextureEffect, error) {
	if s == nil || !s.valid(object) || !s.nodes[object].textureEffect() || s.nodes[object].texture == nil {
		return nil, errors.New("invalid retained CURRENT texture effect")
	}
	return s.nodes[object].texture, nil
}

func (s *CurrentTree) SetTextureEffectProjection(object int, value [9]float32) error {
	t, err := s.textureEffectPayload(object)
	if err != nil {
		return err
	}
	t.projection = value
	return nil
}

func (s *CurrentTree) SetTextureEffectTranslation(object int, value NIFVec3) error {
	t, err := s.textureEffectPayload(object)
	if err != nil {
		return err
	}
	t.translation = value
	return nil
}

func (s *CurrentTree) SetTextureEffectType(object int, value uint32) error {
	t, err := s.textureEffectPayload(object)
	if err != nil {
		return err
	}
	t.kind = value
	return nil
}

func (s *CurrentTree) SetTextureEffectFilter(object int, value uint32) error {
	t, err := s.textureEffectPayload(object)
	if err != nil {
		return err
	}
	t.filter = value
	return nil
}

func (s *CurrentTree) SetTextureEffectClamp(object int, value uint32) error {
	t, err := s.textureEffectPayload(object)
	if err != nil {
		return err
	}
	t.clamp = value
	return nil
}

func (s *CurrentTree) SetTextureEffectGeneration(object int, value uint32) error {
	t, err := s.textureEffectPayload(object)
	if err != nil {
		return err
	}
	t.generation = value
	return nil
}

func (s *CurrentTree) UpdateTextureEffectDerived(object int) error {
	t, err := s.textureEffectPayload(object)
	if err != nil {
		return err
	}
	t.updateDerived(rawPlotTransform(s.nodes[object].world))
	return nil
}
