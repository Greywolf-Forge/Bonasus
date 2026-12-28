// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/nap"

func currentMapTextureAdmission(observation *nap.CurrentEffectObservation, frame currentTexturePositionFrame,
	query currentTextureFormatQuery) (*currentProjectedTextureBinding, error) {
	binding, err := admitCurrentType1Texture(observation, frame, query)
	if err != nil || binding == nil {
		return binding, err
	}
	if binding.filter != 1 || binding.clamp != 3 {
		return nil, &nap.UnsupportedCurrent{Operation: "map TextureEffect requires actual linear Filter1 and WRAP Clamp3"}
	}
	return binding, nil
}

func currentMapTextureBindingInFrame(binding *currentProjectedTextureBinding,
	preparedFrame, frame currentTexturePositionFrame) (*currentProjectedTextureBinding, error) {
	if binding == nil || frame == preparedFrame {
		return binding, nil
	}
	projection, err := currentType1TextureProjection(binding.observation)
	if err != nil {
		return nil, err
	}
	uv, err := projection.inFrame(frame)
	if err != nil {
		return nil, err
	}
	out := *binding
	out.uv = uv
	return &out, nil
}

func currentMapTextureUniforms(binding *currentProjectedTextureBinding,
	set func(string, float64) error) error {
	if binding == nil {
		return set("map_fog_active", 0)
	}
	for row, names := range [2][4]string{
		{"map_fog_u0", "map_fog_u1", "map_fog_u2", "map_fog_u3"},
		{"map_fog_v0", "map_fog_v1", "map_fog_v2", "map_fog_v3"},
	} {
		for column, name := range names {
			if err := set(name, float64(binding.uv[row][column])); err != nil {
				return err
			}
		}
	}

	return set("map_fog_active", 1)
}
