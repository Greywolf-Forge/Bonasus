// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type CurrentLightCapture struct {
	value           CurrentBoundLight
	exclusionsEmpty bool
}

func (s *CurrentTree) CaptureCurrentLight(object int) (*CurrentLightCapture, error) {
	identity, err := s.EffectIdentity(object)
	if err != nil {
		return nil, err
	}
	kind, err := s.EffectKind(object)
	if err != nil {
		return nil, err
	}
	state, err := s.CurrentLight(object)
	if err != nil {
		return nil, err
	}
	exclusions, err := s.EffectExclusions(object)
	if err != nil {
		return nil, err
	}
	return &CurrentLightCapture{
		value:           CurrentBoundLight{Object: -1, External: true, Identity: identity, Kind: kind, State: state, provenance: (CurrentEffectReference{node: s.nodes[object]}).Provenance()},
		exclusionsEmpty: len(exclusions) == 0,
	}, nil
}

func (c *CurrentLightCapture) Light() (CurrentBoundLight, error) {
	if c == nil || c.value.Identity.issuer == nil {
		return CurrentBoundLight{}, errors.New("invalid CURRENT light capture")
	}
	value := c.value
	value.State = *copyCurrentLight(&c.value.State)
	return value, nil
}

func (c *CurrentLightCapture) Equal(other *CurrentLightCapture) bool {
	if c == nil || other == nil {
		return c == other
	}
	a, b := c.value, other.value
	if a.Object != b.Object || a.External != b.External || a.Identity != b.Identity ||
		a.Kind != b.Kind || a.provenance != b.provenance || a.State.Revision != b.State.Revision ||
		a.State.Value.Enabled != b.State.Value.Enabled || c.exclusionsEmpty != other.exclusionsEmpty {
		return false
	}
	av, bv := a.State.Value, b.State.Value
	for _, pair := range [][2]NIFVec3{
		{a.State.Direction, b.State.Direction},
		{av.Ambient, bv.Ambient}, {av.Diffuse, bv.Diffuse}, {av.Specular, bv.Specular},
	} {
		if math.Float32bits(pair[0].X) != math.Float32bits(pair[1].X) ||
			math.Float32bits(pair[0].Y) != math.Float32bits(pair[1].Y) ||
			math.Float32bits(pair[0].Z) != math.Float32bits(pair[1].Z) {
			return false
		}
	}
	for _, pair := range [][2]float32{
		{av.Dimmer, bv.Dimmer},
		{av.Attenuation[0], bv.Attenuation[0]},
		{av.Attenuation[1], bv.Attenuation[1]},
		{av.Attenuation[2], bv.Attenuation[2]},
	} {
		if math.Float32bits(pair[0]) != math.Float32bits(pair[1]) {
			return false
		}
	}
	if av.Spot == nil || bv.Spot == nil {
		return av.Spot == nil && bv.Spot == nil
	}
	return math.Float32bits(av.Spot[0]) == math.Float32bits(bv.Spot[0]) &&
		math.Float32bits(av.Spot[1]) == math.Float32bits(bv.Spot[1])
}

func (s *CurrentTree) SetRootSunLight(capture *CurrentLightCapture) error {
	if s == nil || !s.valid(s.root) || capture == nil || capture.value.Identity.issuer == nil {
		return errors.New("invalid CURRENT root Sun capture")
	}
	if capture.value.Kind != DynamicDirectionalLight {
		return unsupportedCurrent("CURRENT root Sun is not a Directional light")
	}
	if !capture.exclusionsEmpty {
		return unsupportedCurrent("CURRENT external Sun exclusions have not been qualified empty")
	}
	issuer := capture.value.Identity.issuer
	if s.effects != nil && s.effects != issuer {
		return errors.New("CURRENT root Sun belongs to a foreign process")
	}
	s.effects = issuer
	root := s.nodes[s.root]
	root.rootSun = capture
	s.sunBank = nil
	root.localLights, root.hasLocalLights = CurrentLightsSun, true
	return s.RefreshLightScopes(s.root)
}

func (s *CurrentTree) ExchangeRootSunLight(capture *CurrentLightCapture) error {
	if s == nil || !s.valid(s.root) || capture == nil || capture.value.Identity.issuer == nil {
		return errors.New("invalid CURRENT root Sun bank exchange")
	}
	if capture.value.Kind != DynamicDirectionalLight {
		return unsupportedCurrent("CURRENT root Sun bank is not a Directional light")
	}
	if !capture.exclusionsEmpty {
		return unsupportedCurrent("CURRENT external Sun exclusions have not been qualified empty")
	}
	previous := s.nodes[s.root].rootSun
	if previous == nil {
		return unsupportedCurrent("CURRENT root Sun bank exchange requires an existing physical attachment")
	}
	identity := capture.value.Identity
	if previous.value.Identity != identity || s.effects != identity.issuer {
		return errors.New("CURRENT root Sun bank exchange changes its physical owner")
	}

	if previous == capture && s.sunBank == capture && s.sunNodes == len(s.nodes) {
		return nil
	}
	for _, node := range s.nodes {
		if node == nil {
			continue
		}
		if node.rootSun != nil && node.rootSun.value.Identity == identity {
			node.rootSun = capture
		}
		if node.lightBinding.sun != nil && node.lightBinding.sun.value.Identity == identity {
			node.lightBinding.sun = capture
		}
	}
	s.sunBank, s.sunNodes = capture, len(s.nodes)
	return nil
}

func (c *CurrentLightCapture) GlobalDiffuse() (NIFVec3, error) {
	light, err := c.Light()
	if err != nil {
		return NIFVec3{}, err
	}
	v := light.State.Value
	return currentLightProduct(v.Dimmer, v.Diffuse)
}
