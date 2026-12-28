// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/fxscan"
	"bonasusx5/internal/nap"
)

type currentUnitGlobalVectorReceiver interface {
	currentUnitMatrixReceiver
	ApplyGlobalVector(int) error
}

func bindCurrentUnitGlobalVector(receiver currentUnitGlobalVectorReceiver, parameter int,
	table *fxscan.D3D9ConstantTable, first uint32,
	scratch *fxscan.ShaderFloatBindingScratch, upload func([]uint32) error) error {
	if receiver == nil {
		return errors.New("named Unit GLOBAL vector has no selected effect receiver")
	}
	if err := receiver.ApplyGlobalVector(parameter); err != nil {
		return err
	}
	snapshot, err := receiver.ParameterSnapshot(parameter)
	if err != nil {
		return err
	}
	effect, _ := receiver.Compiled()
	return bindCurrentUnitVectorValue(effect, snapshot, table, first, scratch, upload)
}

func bindCurrentUnitVectorValue(effect *fxscan.CompiledEffect, snapshot nap.CurrentShaderParameterSnapshot,
	table *fxscan.D3D9ConstantTable, first uint32,
	scratch *fxscan.ShaderFloatBindingScratch, upload func([]uint32) error) error {
	bindings, unbound, err := fxscan.BindShaderFloatInputsInto(scratch, effect, table, fxscan.FXInputs{
		snapshot.Name: {Type: snapshot.Type, Words: snapshot.Words},
	})
	if err != nil {
		return err
	}
	var words [3]uint32
	if len(unbound) != 0 || len(bindings) != len(words) {
		return errors.New("named Unit GLOBAL float3 did not fill exactly its declared XYZ components")
	}
	for i, binding := range bindings {
		if binding.Register.Bank != 4 || uint64(binding.Register.Component) != uint64(first)*4+uint64(i) {
			return fmt.Errorf("named Unit GLOBAL component %d is outside its declared XYZ range", i)
		}
		words[i] = binding.Bits
	}
	if upload == nil {
		return errors.New("named Unit GLOBAL vector has no native constant receiver")
	}
	return upload(words[:])
}
