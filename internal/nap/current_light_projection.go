// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math/bits"
	"slices"
)

type CurrentLightInput struct {
	State   CurrentEffectStateIdentity
	Lights  []CurrentBoundLight
	Program CurrentLightProgram
}

type CurrentDirectionalPayload struct {
	Identity                              EffectIdentity
	Revision                              uint32
	Direction, Ambient, Diffuse, Specular NIFVec3
}

type CurrentDirectionalProjection struct {
	GlobalAmbient                                uint32
	AmbientSource, DiffuseSource, EmissiveSource uint32
	Lights                                       []CurrentDirectionalPayload
}

func currentDirectionalPayload(light CurrentDeviceLight) CurrentDirectionalPayload {
	return CurrentDirectionalPayload{
		Identity: light.Identity, Revision: light.Revision, Direction: light.Direction,
		Ambient: light.Ambient, Diffuse: light.Diffuse, Specular: light.Specular,
	}
}

func sameCurrentPhysicalBank(a, b CurrentBoundLight) bool {

	a.Object, b.Object = -1, -1
	a.External, b.External = true, true
	return (&CurrentLightCapture{value: a}).Equal(&CurrentLightCapture{value: b})
}

func (d *CurrentLightDevice) ProjectDirectionalBatch(inputs []CurrentLightInput) ([]CurrentDirectionalProjection, error) {
	if err := d.valid(); err != nil {
		return nil, err
	}
	if d.cacheValid || len(d.active) != 0 {
		return nil, errors.New("CURRENT Directional projection requires the BeginScene boundary before Bind")
	}
	type stateKey struct {
		state      CurrentEffectStateIdentity
		usesLights bool
	}
	banks := make(map[EffectIdentity]CurrentBoundLight)
	lists := make(map[stateKey][]EffectIdentity)
	fresh := make(map[EffectIdentity]bool)
	owner := d.issuer
	for _, input := range inputs {
		p := input.Program
		if !p.Observed || p.ReplaceWithBase || p.LightMode != 1 || (p.MaterialSource != 0 && p.MaterialSource != 2) {
			return nil, unsupportedCurrent("CURRENT Directional projection requires observed ordinary lit MCS0/2")
		}

		if p.MaterialSource == d.materialSource {
			want := uint32(0)
			if p.MaterialSource == 2 {
				want = 1
			}
			if d.diffuseSource != want || d.ambientSource != want || d.emissiveSource != 0 {
				return nil, unsupportedCurrent("CURRENT Directional projection has external selectors inconsistent with its retained MCS")
			}
		}
		if err := d.validateBinding(input.State, input.Lights); err != nil {
			return nil, err
		}
		ids := make([]EffectIdentity, len(input.Lights))
		active := 0
		for index, light := range input.Lights {
			if owner == nil {
				owner = light.Identity.issuer
			}
			if light.Identity.issuer != owner {
				return nil, errors.New("CURRENT Directional batch mixes physical process owners")
			}
			ids[index] = light.Identity
			if old, exists := banks[light.Identity]; exists {
				if !sameCurrentPhysicalBank(old, light) {
					return nil, errors.New("CURRENT Directional batch has conflicting raw banks for one physical light")
				}
			} else {
				banks[light.Identity] = light
			}
			if currentDeviceCandidate(light) {
				active++
				if d.lights[light.Identity] == nil {
					fresh[light.Identity] = true
				}
			}
		}
		if active > 4 {
			return nil, unsupportedCurrent("CURRENT Directional projection exceeds the qualified four-active payload domain")
		}
		key := stateKey{input.State, true}
		if old, exists := lists[key]; exists {
			if !slices.Equal(old, ids) {
				return nil, errors.New("CURRENT Directional batch changes the ordered light list of one physical effect state")
			}
		} else {
			lists[key] = ids
		}
	}
	free := 1024
	for _, word := range d.occupied {
		free -= bits.OnesCount32(word)
	}
	if len(fresh) > free {
		return nil, unsupportedCurrent("CURRENT Directional batch cannot fit its possible source logical reservations")
	}

	out := make([]CurrentDirectionalProjection, len(inputs))
	for index, input := range inputs {
		result := CurrentDirectionalProjection{GlobalAmbient: 0xff000000}
		if input.Program.MaterialSource == 2 {
			result.AmbientSource, result.DiffuseSource = 1, 1
		}
		for _, light := range input.Lights {
			if !currentDeviceCandidate(light) {
				continue
			}
			var value CurrentDeviceLight
			if prior := d.lights[light.Identity]; prior != nil && prior.value.Revision == light.State.Revision {

				value = prior.value
			} else {
				var err error

				value, err = makeCurrentDeviceLight(light, 0)
				if err != nil {
					return nil, err
				}
			}
			result.Lights = append(result.Lights, currentDirectionalPayload(value))
		}
		out[index] = result
	}
	return out, nil
}
