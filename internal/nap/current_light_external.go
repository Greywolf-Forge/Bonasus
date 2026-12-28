// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"
)

func (s *CurrentTree) AttachCapturedLight(node int, capture *CurrentLightCapture) error {
	links, err := s.currentNodeEffects(node)
	if err != nil {
		return err
	}
	if capture == nil || capture.value.Identity.issuer == nil || !capture.exclusionsEmpty {
		return errors.New("CURRENT external light lacks a physical capture with observed empty exclusions")
	}
	switch capture.value.Kind {
	case DynamicAmbientLight, DynamicDirectionalLight, DynamicPointLight, DynamicSpotLight:
	default:
		return errors.New("CURRENT external capture is not a light")
	}
	if len(links) != 0 {
		return unsupportedCurrent("CURRENT mixed local/external Node effect list requires its pointer namespace")
	}
	if s.effects != nil && s.effects != capture.value.Identity.issuer {
		return errors.New("CURRENT external light belongs to another process")
	}
	s.effects = capture.value.Identity.issuer
	owner := s.nodes[node]
	for _, prior := range owner.capturedLights {
		if prior.value.Identity == capture.value.Identity {
			return nil
		}
	}
	owner.capturedLights = slices.Insert(owner.capturedLights, 0, capture)
	return nil
}

func (s *CurrentTree) CurrentCapturedLights(node int) ([]*CurrentLightCapture, error) {
	if _, err := s.currentNodeEffects(node); err != nil {
		return nil, err
	}
	return slices.Clone(s.nodes[node].capturedLights), nil
}
func insertCapturedLight(binding currentLightBinding, capture *CurrentLightCapture) (currentLightBinding, error) {
	if capture == nil || capture.value.Identity.issuer == nil || !capture.exclusionsEmpty {
		return binding, errors.New("invalid reached external light binding")
	}
	for _, prior := range binding.captures {
		if prior.value.Identity == capture.value.Identity {
			return binding, nil
		}
	}
	binding.captures = append(slices.Clone(binding.captures), capture)
	return binding, nil
}
