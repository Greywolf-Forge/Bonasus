//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"math"

	"bonasusx5/internal/fxscan"
	"bonasusx5/internal/nap"
)

func currentUnitMechFadeRange(effect *fxscan.CompiledEffect, pixel *fxscan.FXPayload) (fxscan.D3D9ConstantTable, error) {
	var result fxscan.D3D9ConstantTable
	if effect == nil || pixel == nil || pixel.Shader == nil || len(effect.Parameters) <= 15 {
		return result, errors.New("Mech fade lost its actual effect/pixel program")
	}
	parameter := effect.Parameters[15]
	if parameter.Name != "fUnitFade" || len(parameter.Annotations) != 0 || parameter.TypeID < 0 || parameter.TypeID >= len(effect.Types) {
		return result, errors.New("Mech fade lost its authored descriptor15")
	}
	typ := effect.Types[parameter.TypeID]
	if typ.Name != "fUnitFade" || typ.Semantic != "MATERIALDIFFUSE" || typ.Type != 3 || typ.Class != 1 || typ.Rows != 1 || typ.Columns != 4 || typ.Elements != 0 {
		return result, errors.New("Mech fade requires its nonarray MATERIALDIFFUSE float4")
	}
	found := false
	for _, table := range pixel.Shader.ConstantTables {
		for index, constant := range table.Constants {
			if constant.RegisterSet != 2 || constant.RegisterIndex != 1 {
				continue
			}
			if found || constant.Name != "fUnitFade" || constant.RegisterCount != 1 || len(constant.EffectParameters) != 1 || constant.EffectParameters[0] != 15 || constant.TypeID < 0 || constant.TypeID >= len(table.Types) {
				return result, errors.New("Mech fade requires its exact PS c1 range")
			}
			compiled := table.Types[constant.TypeID]
			if compiled.Type != 3 || compiled.Class != 1 || compiled.Rows != 1 || compiled.Columns != 4 || compiled.Elements != 1 {
				return result, errors.New("Mech fade lost its CTAB float4")
			}
			result = table
			result.Constants = table.Constants[index : index+1 : index+1]
			found = true
		}
	}
	if !found {
		return result, errors.New("Mech fade has no actual PS c1 range")
	}
	return result, nil
}

type currentUnitMechFadeReceiver interface {
	currentUnitMatrixReceiver
	SetVector(int, [4]uint32) error
}

func bindCurrentUnitMechFade(receiver currentUnitMechFadeReceiver, material *nap.NIFMaterialPropertyRaw,
	table *fxscan.D3D9ConstantTable, scratch *fxscan.ShaderFloatBindingScratch, upload func([]uint32) error) error {
	if receiver == nil {
		return errors.New("Mech fade has no actual effect receiver")
	}
	if material != nil {
		values := [4]uint32{math.Float32bits(material.Diffuse.X), math.Float32bits(material.Diffuse.Y), math.Float32bits(material.Diffuse.Z), math.Float32bits(material.Alpha)}
		if err := receiver.SetVector(15, values); err != nil {
			return err
		}
	}
	snapshot, err := receiver.ParameterSnapshot(15)
	if err != nil {
		return err
	}
	effect, _ := receiver.Compiled()
	bindings, unbound, err := fxscan.BindShaderFloatInputsInto(scratch, effect, table, fxscan.FXInputs{snapshot.Name: {Type: snapshot.Type, Words: snapshot.Words}})
	if err != nil {
		return err
	}
	var words [4]uint32
	if len(unbound) != 0 || len(bindings) != len(words) {
		return errors.New("Mech fade did not fill exactly PS c1 XYZW")
	}
	for i, binding := range bindings {
		if binding.Register.Bank != 4 || binding.Register.Component != uint32(4+i) {
			return errors.New("Mech fade escaped its actual PS c1 range")
		}
		words[i] = binding.Bits
	}
	if upload == nil {
		return errors.New("Mech fade has no native constant receiver")
	}
	return upload(words[:])
}

func currentUnitMechTextureSource(shape *nap.RestShape, slot int) (*nap.CurrentSourceTextureObservation, error) {
	if shape == nil || slot < 0 {
		return nil, &nap.UnsupportedCurrent{Operation: "Mech texture getter requires its reached Geometry"}
	}

	if shape.Texturing == nil || slot >= len(shape.Texturing.Textures) || !shape.Texturing.Textures[slot].Enabled {
		return nil, nil
	}
	source, known, err := shape.Texturing.Textures[slot].ObserveCurrentSourceTexture()
	if err != nil {
		return nil, err
	}
	if !known {
		return nil, &nap.UnsupportedCurrent{Operation: "Mech Map SOURCE has not reached constructor/Link"}
	}
	return source, nil
}

func bindCurrentUnitMechTextures(gloss bool, alpha *nap.NIFAlphaPropertyRaw, set func(int, int) error, publishAlpha func(int, float64) error, bind func(int) error) error {
	slots := [...]int{2, 6, 3, 4}
	count := currentUnitMechSamplerCount(gloss)
	for offset, slot := range slots[:count] {
		if err := set(16+offset, slot); err != nil {
			return err
		}
	}

	if gloss {
		alpha = nil
	}
	function, reference := currentUnitAlphaTestValues(alpha)
	if err := publishAlpha(function, reference); err != nil {
		return err
	}
	parameters := [...]int{16, 17, 18, 19}
	if gloss {
		parameters = [4]int{16, 18, 17, 19}
	}
	for _, parameter := range parameters[:count] {
		if err := bind(parameter); err != nil {
			return err
		}
	}
	return nil
}
