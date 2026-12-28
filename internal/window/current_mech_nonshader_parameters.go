//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"math"

	"bonasusx5/internal/nap"
)

type currentMechNonShaderParameterReceiver interface {
	SetMatrix(int, [16]uint32) error
	ApplyGlobalInteger(int) error
}

func applyCurrentMechNonShaderPrefix(receiver currentMechNonShaderParameterReceiver, capture func(int) error,
	getDecal func() (nap.NIFMatrix3Raw, bool, error)) error {
	matrix, present, err := getDecal()
	if err != nil {
		return err
	}
	var actual *nap.NIFMatrix3Raw
	if present {
		actual = &matrix
	}
	if err := receiver.SetMatrix(11, currentEffectTextureMatrix4(actual)); err != nil {
		return err
	}
	if err := capture(11); err != nil {
		return err
	}
	if err := receiver.ApplyGlobalInteger(14); err != nil {
		return err
	}
	return capture(14)
}

func currentMechNonShaderParameterValue(parameter int, value nap.CurrentShaderParameterSnapshot,
	upload func(string, [4]uint32) error) error {
	switch parameter {
	case 11:
		if value.Name != "mtxDecalTexture" || value.Type != 3 || len(value.Words) != 16 {
			return unboundCurrentMechNonShader("detached DECAL lost its actual float4x4 extent")
		}
		for column, name := range [...]string{"mech_decal_x", "mech_decal_y"} {
			words := [4]uint32{value.Words[column], value.Words[4+column], value.Words[8+column], value.Words[12+column]}
			if err := upload(name, words); err != nil {
				return err
			}
		}
		return nil
	case 14:
		if value.Name != "dwTeamColor" || value.Type != 2 || len(value.Words) != 1 {
			return unboundCurrentMechNonShader("detached GLOBAL color lost its actual DWORD")
		}
		word := value.Words[0]
		return upload("mech_factor", [4]uint32{
			math.Float32bits(float32((word>>16)&255) / 255),
			math.Float32bits(float32((word>>8)&255) / 255),
			math.Float32bits(float32(word&255) / 255),
			math.Float32bits(float32(word>>24) / 255),
		})
	default:
		return unboundCurrentMechNonShader("has no used numeric descriptor outside11/14")
	}
}
