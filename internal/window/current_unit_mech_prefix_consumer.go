//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/fxscan"
	"bonasusx5/internal/nap"
)

type currentUnitMechPrefixValue struct {
	Parameter int
	Register  uint32
	Vector    [3]uint32
	Matrix    [16]uint32
	Rows      uint32
}

func prepareCurrentUnitMechPrefixParameter(program *currentUnitProgram,
	operands currentUnitNamedSkinOperands, legacy *nap.CurrentShaderParameterObservation, parameter int,
	scratch *fxscan.ShaderFloatBindingScratch) (currentUnitMechPrefixValue, error) {
	if err := program.check(); err != nil {
		return currentUnitMechPrefixValue{}, err
	}
	profile := program.rawSkin
	if profile == nil || !profile.mech || profile.selection.Technique == nil {
		return currentUnitMechPrefixValue{}, errors.New("Mech immutable prefix lost its actual selected program")
	}
	if parameter == 10 && !profile.gloss {
		return currentUnitMechPrefixValue{}, &nap.UnsupportedCurrent{Operation: "plain Mech does not read INVVIEW descriptor10"}
	}
	technique := profile.selection.Technique
	if technique.Source().EffectSHA256 != currentUnitMechEffectSHA {
		return currentUnitMechPrefixValue{}, errors.New("Mech immutable prefix belongs to another effect")
	}
	value, err := operands.ShaderParameterSnapshot(technique, parameter, legacy)
	if err != nil {
		return currentUnitMechPrefixValue{}, err
	}
	effect, _ := technique.Compiled()
	vertex, _, err := technique.PassPrograms(0)
	if err != nil {
		return currentUnitMechPrefixValue{}, err
	}
	return prepareCurrentUnitMechPrefixValue(effect, vertex, parameter, value, scratch)
}

func prepareCurrentUnitMechPrefixValue(effect *fxscan.CompiledEffect, vertex *fxscan.FXPayload,
	parameter int, snapshot nap.CurrentShaderParameterSnapshot,
	scratch *fxscan.ShaderFloatBindingScratch) (currentUnitMechPrefixValue, error) {
	table, err := currentUnitMechPrefixRange(effect, vertex, parameter)
	if err != nil {
		return currentUnitMechPrefixValue{}, err
	}
	out := currentUnitMechPrefixValue{Parameter: parameter, Register: uint32(table.Constants[0].RegisterIndex)}
	if parameter <= 8 {
		err = bindCurrentUnitVectorValue(effect, snapshot, &table, out.Register, scratch, func(words []uint32) error {
			copy(out.Vector[:], words)
			return nil
		})
	} else {
		out.Rows = uint32(table.Constants[0].RegisterCount)
		err = bindCurrentUnitMatrixValue(effect, snapshot, &table, out.Register, out.Rows, scratch, func(words []uint32) error {
			copy(out.Matrix[:], words)
			return nil
		})
	}
	if err != nil {
		return currentUnitMechPrefixValue{}, err
	}
	return out, nil
}
