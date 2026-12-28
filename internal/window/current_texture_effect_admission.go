// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

type currentTextureFormatQuery func(*nap.CurrentSourceTextureObservation) (uint32, error)

type currentProjectedTextureBinding struct {
	observation           *nap.CurrentEffectObservation
	source                *nap.CurrentSourceTextureObservation
	uv                    [2][4]float32
	format, filter, clamp uint32
}

func currentReachedTextureSource(state nap.CurrentTextureEffectState) (*nap.CurrentSourceTextureObservation, error) {
	if !state.Value.Enabled {
		return nil, nil
	}
	if !state.SourceTextureObserved {
		return nil, &nap.UnsupportedCurrent{Operation: "texture effect has no observed actual source owner"}
	}
	return state.SourceTexture, nil
}

func admitCurrentType1Texture(observation *nap.CurrentEffectObservation, frame currentTexturePositionFrame,
	query currentTextureFormatQuery) (*currentProjectedTextureBinding, error) {
	if observation == nil || observation.Kind() != nap.DynamicTextureEffect {
		return nil, errors.New("texture admission requires an actual TextureEffect observation")
	}
	state, err := observation.TextureEffect()
	if err != nil {
		return nil, err
	}
	source, err := currentReachedTextureSource(state)
	if err != nil || source == nil {
		return nil, err
	}
	if query == nil {
		return nil, &nap.UnsupportedCurrent{Operation: "texture effect has no actual renderer format query"}
	}
	format, err := query(source)
	if err != nil {
		return nil, err
	}
	if format == 0x16 {
		return nil, nil
	}

	projection, err := currentType1TextureProjection(observation)
	if err != nil {
		return nil, err
	}
	uv, err := projection.inFrame(frame)
	if err != nil {
		return nil, err
	}
	return &currentProjectedTextureBinding{
		observation: observation, source: source, uv: uv,
		format: format, filter: state.Value.Filter, clamp: state.Value.Clamp,
	}, nil
}
