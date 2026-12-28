// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

type particleGrowFadeCurrent struct {
	growTime       float32
	growGeneration uint16
	fadeTime       float32
	fadeGeneration uint16
}

func newParticleGrowFadeCurrent(source *nap.NIFParticleGrowFade) particleGrowFadeCurrent {
	current := particleGrowFadeCurrent{}
	if source != nil {
		current.growTime = source.GrowTime
		current.growGeneration = source.GrowGeneration
		current.fadeTime = source.FadeTime
		current.fadeGeneration = source.FadeGeneration
	}
	return current
}

func (e *ParticleInstance) currentGrowFade(record int32) (particleGrowFadeCurrent, error) {
	if e == nil {
		return particleGrowFadeCurrent{}, errors.New("GrowFade lacks its current receiver")
	}
	input, exists := e.modifierLinks.inputs[record]
	physical := e.modifierLinks.physical[record]
	payload := e.modifierLinks.payloads[record]
	if !exists || input.kind != "NiPSysGrowFadeModifier" || physical.IsNull() ||
		physical.Type() != input.kind || payload == nil || payload.instance != e ||
		payload.record != record || payload.nameFreed {
		return particleGrowFadeCurrent{}, errors.New("GrowFade lacks its live physical current suffix")
	}
	return input.growFade, nil
}
