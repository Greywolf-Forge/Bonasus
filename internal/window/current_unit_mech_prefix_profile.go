//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/fxscan"
	"bonasusx5/internal/nap"
)

const currentUnitMechEffectSHA = "987d2a657d5cd2fd3ce5c05b7e282ea296fd3d071e977bae6ace575e1983057c"

func currentUnitMechRawSkinStages(t *nap.CurrentShaderTechnique) (*currentUnitRawSkinProgram, *fxscan.FXPayload, error) {
	if t == nil {
		return nil, nil, &nap.UnsupportedCurrent{Operation: "Mech prefix has no reached technique"}
	}
	if t.Source().EffectSHA256 != currentUnitMechEffectSHA || t.PassCount() != 1 {
		return nil, nil, &nap.UnsupportedCurrent{Operation: "Mech prefix requires its qualified actual complete effect and single pass"}
	}
	vs, ps, err := t.PassPrograms(0)
	if err != nil {
		return nil, nil, err
	}
	effect, ordinal := t.Compiled()
	gloss, err := currentUnitMechCompiledProfile(effect, ordinal, vs, ps)
	if err != nil {
		return nil, nil, err
	}
	if t.Source().Technique != effect.Techniques[ordinal].Name || t.Source().Implementation != 0 {
		return nil, nil, &nap.UnsupportedCurrent{Operation: "Mech prefix requires its qualified actual group/default implementation"}
	}
	return &currentUnitRawSkinProgram{team: true, gloss: gloss, mech: true}, vs, nil
}

func currentUnitMechCompiledProfile(effect *fxscan.CompiledEffect, ordinal int, vs, ps *fxscan.FXPayload) (bool, error) {
	gloss, err := currentUnitMechVertexGloss(vs)
	if err != nil {
		return false, err
	}
	name, pixelSHA, pixelConstants := "TCiv4MechShader", currentUnitPlainMechPixelSHA, 4
	if gloss {
		name, pixelSHA, pixelConstants = "TCiv4MechShaderGloss", currentUnitGlossMechPixelSHA, 6
	}
	if effect == nil || ordinal < 0 || ordinal >= len(effect.Techniques) || effect.Techniques[ordinal].Name != name || ps == nil || ps.Shader == nil || ps.SHA256 != pixelSHA {
		return false, &nap.UnsupportedCurrent{Operation: "Mech prefix has no translation for the selected actual group/VS/PS"}
	}
	if err := currentUnitMechPassProfile(effect, ordinal); err != nil {
		return false, err
	}
	if err := currentUnitMechSamplerProfile(effect, ordinal, 0, ps); err != nil {
		return false, err
	}
	if err := currentUnitMechPrefixParameters(effect, vs); err != nil {
		return false, err
	}
	if len(ps.Shader.ConstantTables) != 1 || len(ps.Shader.ConstantTables[0].Constants) != pixelConstants {
		return false, &nap.UnsupportedCurrent{Operation: "Mech pixel CTAB has additional or missing descriptors"}
	}
	if _, err := currentFlagGlossParameterRange(effect, ps, 13, "f3TeamColor", "GLOBAL", 0, 1, true); err != nil {
		return false, err
	}
	if _, err := currentUnitMechFadeRange(effect, ps); err != nil {
		return false, err
	}
	return gloss, nil
}

func (profile *currentUnitRawSkinProgram) readMechBindings(t *nap.CurrentShaderTechnique, vs *fxscan.FXPayload) error {
	if err := profile.readPaletteBindings(t, vs); err != nil {
		return err
	}
	effect, _ := t.Compiled()
	var err error
	profile.decalParameter, profile.decalTable, err = currentUnitMechDecalRange(effect, vs)
	if err != nil {
		return err
	}
	if profile.paletteParameter != 12 || profile.decalParameter != 11 || (profile.gloss && profile.invViewParameter != 10) {
		return errors.New("Mech prefix lost its actual palette/DECAL/optional INVVIEW descriptor order")
	}
	return nil
}

func currentUnitMechRawSkinTechnique(t *nap.CurrentShaderTechnique) (*currentUnitRawSkinProgram, error) {
	profile, vs, err := currentUnitMechRawSkinStages(t)
	if err != nil {
		return nil, err
	}
	if err := profile.readMechBindings(t, vs); err != nil {
		return nil, err
	}
	return profile, nil
}

func currentUnitMechRawSkinSelection(selection nap.CurrentShaderSelection) (*currentUnitRawSkinProgram, error) {
	t := selection.Technique
	if !selection.Initialized || t == nil || selection.Declaration == nil {
		return nil, &nap.UnsupportedCurrent{Operation: "Mech prefix requires completed actual shader Initialize/declaration"}
	}
	profile, vs, err := currentUnitMechRawSkinStages(t)
	if err != nil {
		return nil, err
	}
	profile.selection = selection
	if selection.Palette != (nap.CurrentShaderPalette{Rows: 3}) || !selection.UsesRenderState || selection.UsesLightState {
		return nil, &nap.UnsupportedCurrent{Operation: "Mech prefix requires reached semantic35, inherited Ni render state and no inherited light-state suffix"}
	}
	if err := profile.readMechBindings(t, vs); err != nil {
		return nil, err
	}
	_, stride, err := selection.Declaration.Layout()
	if err != nil {
		return nil, err
	}
	elements := selection.Declaration.Elements()
	if stride != 48 || len(elements) != 5 {
		return nil, &nap.UnsupportedCurrent{Operation: "Mech VS requires its actual FLOAT3/FLOAT3/FLOAT2/W3/D3DCOLOR declaration"}
	}
	expected := map[uint32][2]uint32{0: {0, 2}, 1: {1, 2}, 2: {2, 4}, 3: {3, 2}, 5: {5, 1}}
	for _, element := range elements {
		entry, found := expected[element.Usage]
		if !found || element.Semantic != entry[0] || element.Type != entry[1] || element.Method != 0 || element.UsageIndex != 0 {
			return nil, &nap.UnsupportedCurrent{Operation: "Mech declaration differs from the selected VS input contract"}
		}
		delete(expected, element.Usage)
	}
	return profile, nil
}

func currentUnitMechPrefixParameters(effect *fxscan.CompiledEffect, vs *fxscan.FXPayload) error {
	gloss, err := currentUnitMechVertexGloss(vs)
	if err != nil {
		return err
	}
	count := 6
	if gloss {
		count = 7
	}
	if len(vs.Shader.ConstantTables) != 1 || len(vs.Shader.ConstantTables[0].Constants) != count {
		return &nap.UnsupportedCurrent{Operation: "Mech vertex CTAB has additional or missing descriptors"}
	}
	for parameter := 6; parameter <= 11; parameter++ {
		if parameter == 10 && !gloss {
			continue
		}
		if _, err := currentUnitMechPrefixRange(effect, vs, parameter); err != nil {
			return err
		}
	}
	return nil
}

func currentUnitMechPrefixRange(effect *fxscan.CompiledEffect, vs *fxscan.FXPayload, parameter int) (fxscan.D3D9ConstantTable, error) {
	bindings := [...]struct {
		name, semantic string
		first, count   uint16
		vector         bool
	}{
		{"f3MechLightDir", "GLOBAL", 69, 1, true},
		{"f3MechLightDiffuse", "GLOBAL", 70, 1, true},
		{"f3MechAmbientColor", "GLOBAL", 71, 1, true},
		{"mtxViewProj", "VIEWPROJ", 60, 4, false},
		{"mtxInvView", "INVVIEW", 64, 3, false},
		{"mtxDecalTexture", "TEXTRANSFORMDECAL", 67, 2, false},
	}
	if parameter < 6 || parameter >= 6+len(bindings) {
		return fxscan.D3D9ConstantTable{}, errors.New("Mech prefix CTAB request is outside descriptors6..11")
	}
	gloss, err := currentUnitMechVertexGloss(vs)
	if err != nil {
		return fxscan.D3D9ConstantTable{}, err
	}
	if parameter == 10 && !gloss {
		return fxscan.D3D9ConstantTable{}, &nap.UnsupportedCurrent{Operation: "plain Mech does not consume INVVIEW descriptor10"}
	}
	binding := bindings[parameter-6]
	if !gloss && (parameter <= 8 || parameter == 11) {
		binding.first -= 3
	}
	table, err := currentFlagGlossParameterRange(effect, vs, parameter, binding.name, binding.semantic,
		binding.first, binding.count, binding.vector)
	if err != nil {
		return table, fmt.Errorf("Mech prefix descriptor%d: %w", parameter, err)
	}
	return table, nil
}
