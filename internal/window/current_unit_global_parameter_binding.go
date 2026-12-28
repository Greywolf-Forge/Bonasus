// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/fxscan"
	"bonasusx5/internal/nap"
)

type currentUnitMatrixReceiver interface {
	ParameterSnapshot(int) (nap.CurrentShaderParameterSnapshot, error)
	Compiled() (*fxscan.CompiledEffect, int)
}

type currentUnitGlobalMatrixReceiver interface {
	currentUnitMatrixReceiver
	ApplyGlobalMatrix(int) error
}

func bindCurrentUnitGlobalMatrix(receiver currentUnitGlobalMatrixReceiver, parameter int,
	table *fxscan.D3D9ConstantTable, first, registers uint32,
	scratch *fxscan.ShaderFloatBindingScratch, upload func([]uint32) error) error {
	if receiver == nil {
		return errors.New("raw Unit GLOBAL draw has no selected effect receiver")
	}
	if err := receiver.ApplyGlobalMatrix(parameter); err != nil {
		return err
	}
	return bindCurrentUnitMatrixSnapshot(receiver, parameter, table, first, registers, scratch, upload)
}

func bindCurrentUnitMatrixSnapshot(receiver currentUnitMatrixReceiver, parameter int,
	table *fxscan.D3D9ConstantTable, first, registers uint32,
	scratch *fxscan.ShaderFloatBindingScratch, upload func([]uint32) error) error {
	snapshot, err := receiver.ParameterSnapshot(parameter)
	if err != nil {
		return err
	}
	effect, _ := receiver.Compiled()
	return bindCurrentUnitMatrixValue(effect, snapshot, table, first, registers, scratch, upload)
}

func bindCurrentUnitMatrixValue(effect *fxscan.CompiledEffect, snapshot nap.CurrentShaderParameterSnapshot,
	table *fxscan.D3D9ConstantTable, first, registers uint32,
	scratch *fxscan.ShaderFloatBindingScratch, upload func([]uint32) error) error {
	bindings, unbound, err := fxscan.BindShaderFloatInputsInto(scratch, effect, table, fxscan.FXInputs{
		snapshot.Name: {Type: snapshot.Type, Words: snapshot.Words},
	})
	if err != nil {
		return err
	}

	var words [16]uint32
	if registers == 0 || registers > 4 || len(unbound) != 0 || uint64(len(bindings)) != uint64(registers)*4 {
		return errors.New("raw Unit matrix snapshot did not fill its declared matrix register prefix")
	}
	for i, binding := range bindings {
		if binding.Register.Bank != 4 || uint64(binding.Register.Component) != uint64(first)*4+uint64(i) {
			return fmt.Errorf("raw Unit matrix component %d is outside its declared contiguous range", i)
		}
		words[i] = binding.Bits
	}
	if upload == nil {
		return errors.New("raw Unit matrix draw has no native constant receiver")
	}
	return upload(words[:len(bindings)])
}

type currentUnitMatrixSetter interface {
	currentUnitMatrixReceiver
	SetMatrix(int, [16]uint32) error
}

func bindCurrentUnitMatrix(receiver currentUnitMatrixSetter, parameter int, matrix [16]uint32,
	table *fxscan.D3D9ConstantTable, first, registers uint32,
	scratch *fxscan.ShaderFloatBindingScratch, upload func([]uint32) error) error {
	if receiver == nil {
		return errors.New("named Unit matrix has no selected effect receiver")
	}
	if err := receiver.SetMatrix(parameter, matrix); err != nil {
		return err
	}
	return bindCurrentUnitMatrixSnapshot(receiver, parameter, table, first, registers, scratch, upload)
}
