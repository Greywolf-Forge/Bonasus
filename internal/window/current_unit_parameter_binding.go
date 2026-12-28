// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/fxscan"
	"bonasusx5/internal/nap"
)

type currentUnitSkinParameterReceiver interface {
	SetMatrixTransposeArray(int, [][16]uint32, uint32) error
	ParameterSnapshotInto([]uint32, int) (nap.CurrentShaderParameterSnapshot, error)
	Compiled() (*fxscan.CompiledEffect, int)
}

type currentUnitSkinParameterScratch struct {
	matrices      [][16]uint32
	snapshotWords []uint32
	fx            fxscan.ShaderFloatBindingScratch
	words         []uint32
}

func bindCurrentUnitSkinParameters(receiver currentUnitSkinParameterReceiver, parameter int,
	table *fxscan.D3D9ConstantTable, registers int, rows []uint32, count uint32,
	scratch *currentUnitSkinParameterScratch, upload func([]uint32) error) error {
	if receiver == nil {
		return errors.New("raw Skin draw has no actual effect parameter receiver")
	}
	var previous [][16]uint32
	if scratch != nil {
		previous = scratch.matrices
	}
	matrices, err := nap.SkinRows35MatricesInto(previous, rows, count)
	if err != nil {
		return err
	}
	if scratch != nil {
		scratch.matrices = matrices
	}
	if err := receiver.SetMatrixTransposeArray(parameter, matrices, count); err != nil {
		return err
	}
	return uploadCurrentUnitSkinParameters(receiver, parameter, table, registers, scratch, upload)
}

func uploadCurrentUnitSkinParameters(receiver currentUnitSkinParameterReceiver, parameter int,
	table *fxscan.D3D9ConstantTable, registers int, scratch *currentUnitSkinParameterScratch, upload func([]uint32) error) error {
	if receiver == nil {
		return errors.New("raw draw has no actual effect parameter receiver")
	}
	var snapshotWords []uint32
	var bindingScratch *fxscan.ShaderFloatBindingScratch
	if scratch != nil {
		bindingScratch = &scratch.fx
		snapshotWords = scratch.snapshotWords
	}
	snapshot, err := receiver.ParameterSnapshotInto(snapshotWords, parameter)
	if err != nil {
		return err
	}
	if scratch != nil {
		scratch.snapshotWords = snapshot.Words
	}
	effect, _ := receiver.Compiled()
	var words []uint32
	if scratch != nil {
		words = scratch.words
	}
	words, err = fxscan.BindShaderFloatRangeInto(words, bindingScratch, effect, table, fxscan.FXInputs{
		snapshot.Name: {Type: snapshot.Type, Words: snapshot.Words},
	}, registers)
	if err != nil {
		return err
	}
	if scratch != nil {
		scratch.words = words
	}
	if upload == nil {
		return errors.New("raw Skin draw has no actual native parameter binder")
	}
	return upload(words)
}
