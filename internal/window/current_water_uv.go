// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/presentation"
)

type WaterSourceUVReport struct {
	Incarnation uint32
	Ordinal     uint64
	Observation presentation.WaterUVObservation
}

type currentWaterUVBinding struct {
	source WaterSourceUVReport
}

func currentWaterUVValues(observation presentation.WaterUVObservation) (uv [2][2][4]float32, alpha float32, err error) {
	for texture := range observation.UV {
		for row := range observation.UV[texture] {
			for column, word := range observation.UV[texture][row] {
				value := math.Float32frombits(word)
				if !currentTextureFinite(float64(value)) {
					return uv, 0, fmt.Errorf("nonfinite Water UV coefficient %d/%d/%d", texture, row, column)
				}
				uv[texture][row][column] = value
			}
		}
	}
	alpha = math.Float32frombits(observation.Alpha)
	if !currentTextureFinite(float64(alpha)) {
		return uv, 0, errors.New("nonfinite reached Water alpha")
	}

	return uv, alpha, nil
}

func currentWaterUVPublication(previous *currentWaterUVBinding, publication *presentation.UnitFramePublication) (*currentWaterUVBinding, error) {
	if publication == nil {
		return nil, errors.New("Water has no detached frame publication")
	}
	if publication.Water == nil {
		return previous, nil
	}
	value := *publication.Water
	if _, _, err := currentWaterUVValues(value); err != nil {
		return nil, err
	}
	frame := publication.Frame
	if frame.Incarnation == 0 || frame.Ordinal == 0 {
		return nil, errors.New("Water observation has no WORLD frame identity")
	}
	return &currentWaterUVBinding{source: WaterSourceUVReport{
		Incarnation: frame.Incarnation, Ordinal: frame.Ordinal, Observation: value,
	}}, nil
}

type waterUVUpload struct {
	writes [2*2*4 + 2]struct {
		name  string
		value float64
	}
	count int
}

func (u *waterUVUpload) add(name string, value float64) {
	u.writes[u.count].name = name
	u.writes[u.count].value = value
	u.count++
}

func (u *waterUVUpload) apply(set func(string, float64) error) error {
	for _, word := range u.writes[:u.count] {
		if err := set(word.name, word.value); err != nil {
			return err
		}
	}
	return nil
}

func prepareWaterUVUpload(previous, binding *currentWaterUVBinding) (waterUVUpload, error) {
	var upload waterUVUpload
	if binding == nil {
		return upload, nil
	}
	value := binding.source.Observation
	uv, alpha, err := currentWaterUVValues(value)
	if err != nil {
		return upload, err
	}
	for texture, names := range [2][2][4]string{
		{{"water_source_u00", "water_source_u01", "water_source_u02", "water_source_u03"},
			{"water_source_v00", "water_source_v01", "water_source_v02", "water_source_v03"}},
		{{"water_source_u10", "water_source_u11", "water_source_u12", "water_source_u13"},
			{"water_source_v10", "water_source_v11", "water_source_v12", "water_source_v13"}},
	} {
		for row := range names {
			for column, name := range names[row] {
				if previous == nil || previous.source.Observation.UV[texture][row][column] != value.UV[texture][row][column] {
					upload.add(name, float64(uv[texture][row][column]))
				}
			}
		}
	}
	if previous == nil || previous.source.Observation.Alpha != value.Alpha {
		upload.add("water_source_alpha", float64(alpha))
	}
	if previous == nil {
		upload.add("water_source_active", 1)
	}
	return upload, nil
}

const waterUVProjectionDeclaration = `
uniform float water_source_active=0.;
uniform float water_source_alpha;
uniform float water_source_u00; uniform float water_source_u01;
uniform float water_source_u02; uniform float water_source_u03;
uniform float water_source_v00; uniform float water_source_v01;
uniform float water_source_v02; uniform float water_source_v03;
uniform float water_source_u10; uniform float water_source_u11;
uniform float water_source_u12; uniform float water_source_u13;
uniform float water_source_v10; uniform float water_source_v11;
uniform float water_source_v12; uniform float water_source_v13;
vec2 source_water_uv0(vec3 position) {
 return vec2(dot(vec4(water_source_u00,water_source_u01,water_source_u02,water_source_u03),vec4(position,1.)),
             dot(vec4(water_source_v00,water_source_v01,water_source_v02,water_source_v03),vec4(position,1.)));
}
vec2 source_water_uv1(vec3 position) {
 return vec2(dot(vec4(water_source_u10,water_source_u11,water_source_u12,water_source_u13),vec4(position,1.)),
             dot(vec4(water_source_v10,water_source_v11,water_source_v12,water_source_v13),vec4(position,1.)));
}
`
