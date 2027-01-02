//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/fxscan"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/silvestris"
)

type currentUnitRawSkinProgram struct {
	family           nap.CurrentSkinStageFamily
	directBaseUV     bool
	selection        nap.CurrentShaderSelection
	rows             int
	team             bool
	fog              bool
	gloss            bool
	mech             bool
	decalParameter   int
	decalTable       fxscan.D3D9ConstantTable
	invViewParameter int
	invViewTable     fxscan.D3D9ConstantTable
	fogParameter     int
	fogTable         fxscan.D3D9ConstantTable
	paletteParameter int
	paletteTable     fxscan.D3D9ConstantTable
}

func currentUnitRawSkinStages(t *nap.CurrentShaderTechnique) (*currentUnitRawSkinProgram, *fxscan.FXPayload, error) {
	family, vs, ps, err := nap.RecognizeCurrentSkinStages(t)
	if err != nil {
		return nil, nil, err
	}
	profile := &currentUnitRawSkinProgram{family: family}
	switch family {
	case nap.CurrentSkinStageStandard:
		profile.directBaseUV = true
	case nap.CurrentSkinStageStandardTeam:
		profile.directBaseUV = true
		profile.team = true
	case nap.CurrentSkinStageFOW:
		profile.fog = true
	case nap.CurrentSkinStageGloss:
		profile.gloss, profile.team = true, true
	default:
		return nil, nil, &nap.UnsupportedCurrent{Operation: "raw Unit receiver has no translation for the selected actual VS/PS"}
	}

	effect, ordinal := t.Compiled()
	qualifySamplers := currentUnitLiteralSamplerProfile
	if profile.fog {
		qualifySamplers = currentUnitFOWSamplerProfile
	} else if profile.gloss {
		qualifySamplers = currentUnitGlossSamplerProfile
	}
	if err := qualifySamplers(effect, ordinal, 0, ps); err != nil {
		return nil, nil, err
	}
	return profile, vs, nil
}

func (profile *currentUnitRawSkinProgram) readPaletteRange(t *nap.CurrentShaderTechnique, vs *fxscan.FXPayload) error {
	effect, ordinal := t.Compiled()
	if effect == nil || ordinal < 0 || ordinal >= len(effect.Techniques) {
		return errors.New("selected Unit technique lost its compiled source")
	}
	states := effect.Techniques[ordinal].Passes[0].States
	if len(states) != 2 || states[0].Operation != 146 || states[1].Operation != 147 {
		return &nap.UnsupportedCurrent{Operation: "raw Unit receiver has unqualified additional/reordered effect pass states"}
	}
	return profile.readPaletteBindings(t, vs)
}

func (profile *currentUnitRawSkinProgram) readPaletteBindings(t *nap.CurrentShaderTechnique, vs *fxscan.FXPayload) error {
	if t == nil || vs == nil || vs.Shader == nil {
		return errors.New("selected Unit palette lost its actual technique/VS")
	}
	effect, _ := t.Compiled()
	if effect == nil {
		return errors.New("selected Unit palette lost its compiled source")
	}

	for _, table := range vs.Shader.ConstantTables {
		for index, constant := range table.Constants {
			if constant.RegisterSet != 2 || constant.RegisterIndex != 0 {
				continue
			}
			if len(constant.EffectParameters) != 1 || constant.TypeID < 0 || constant.TypeID >= len(table.Types) {
				return &nap.UnsupportedCurrent{Operation: "raw Unit palette requires its actual compiled parameter binding"}
			}
			parameter := constant.EffectParameters[0]
			if parameter < 0 || parameter >= len(effect.Parameters) {
				return errors.New("palette binding outside effect parameters")
			}
			id := effect.Parameters[parameter].TypeID
			if id < 0 || id >= len(effect.Types) {
				return errors.New("palette binding lost its effect type")
			}
			declared, compiled := effect.Types[id], table.Types[constant.TypeID]
			if declared.Semantic != "SKINBONEMATRIX3" || declared.Class != 2 || declared.Type != 3 || declared.Rows != 4 || declared.Columns != 3 || compiled.Class != 3 || compiled.Rows != 4 || compiled.Columns != 3 || declared.Elements != uint32(compiled.Elements) || uint32(constant.RegisterCount) != declared.Elements*3 {
				return &nap.UnsupportedCurrent{Operation: "raw Unit semantic35 needs its actual matrixRows/CTAB matrixColumns contract"}
			}
			profile.rows = int(constant.RegisterCount)
			profile.paletteParameter = parameter
			profile.paletteTable = table
			profile.paletteTable.Constants = table.Constants[index : index+1 : index+1]
		}
	}
	if profile.rows == 0 {
		return errors.New("selected raw Unit VS has no bone register range")
	}
	if profile.fog {
		return profile.readFOWRange(t, vs)
	}
	if profile.gloss {
		return profile.readInverseViewRange(t, vs)
	}
	return nil
}

func (profile *currentUnitRawSkinProgram) readFOWRange(t *nap.CurrentShaderTechnique, vs *fxscan.FXPayload) error {
	effect, _ := t.Compiled()
	found := false
	for _, table := range vs.Shader.ConstantTables {
		for index, constant := range table.Constants {
			if constant.RegisterSet != 2 || constant.RegisterIndex != 64 {
				continue
			}
			if found || constant.RegisterCount != 2 || len(constant.EffectParameters) != 1 ||
				constant.TypeID < 0 || constant.TypeID >= len(table.Types) {
				return &nap.UnsupportedCurrent{Operation: "raw FOW requires its actual two-register matrix CTAB"}
			}
			parameter := constant.EffectParameters[0]
			if parameter < 0 || parameter >= len(effect.Parameters) {
				return errors.New("FOW binding outside effect parameters")
			}
			id := effect.Parameters[parameter].TypeID
			if id < 0 || id >= len(effect.Types) {
				return errors.New("FOW binding lost its effect type")
			}
			declared, compiled := effect.Types[id], table.Types[constant.TypeID]
			if declared.Semantic != "GLOBAL" || declared.Class != 2 || declared.Type != 3 ||
				declared.Rows != 4 || declared.Columns != 4 || declared.Elements != 0 ||
				compiled.Class != 3 || compiled.Type != 3 || compiled.Rows != 4 || compiled.Columns != 4 || compiled.Elements != 1 {
				return &nap.UnsupportedCurrent{Operation: "raw FOW requires its full matrixRows value and matrixColumns CTAB"}
			}
			profile.fogParameter = parameter
			profile.fogTable = table
			profile.fogTable.Constants = table.Constants[index : index+1 : index+1]
			found = true
		}
	}
	if !found {
		return errors.New("selected raw FOW VS has no qualified GLOBAL matrix prefix")
	}
	return nil
}

func (profile *currentUnitRawSkinProgram) readInverseViewRange(t *nap.CurrentShaderTechnique, vs *fxscan.FXPayload) error {
	effect, _ := t.Compiled()
	parameter, table, err := currentUnitInverseViewRange(effect, vs)
	if err != nil {
		return err
	}
	profile.invViewParameter, profile.invViewTable = parameter, table
	return nil
}

func currentUnitInverseViewRange(effect *fxscan.CompiledEffect, vs *fxscan.FXPayload) (int, fxscan.D3D9ConstantTable, error) {
	var result fxscan.D3D9ConstantTable
	parameter, found := -1, false
	if effect == nil || vs == nil || vs.Shader == nil {
		return -1, result, errors.New("raw Gloss INVVIEW lost its actual compiled effect/VS")
	}
	for _, table := range vs.Shader.ConstantTables {
		for index, constant := range table.Constants {
			if constant.RegisterSet != 2 || constant.RegisterIndex != 64 {
				continue
			}
			if found || constant.RegisterCount != 3 || len(constant.EffectParameters) != 1 ||
				constant.TypeID < 0 || constant.TypeID >= len(table.Types) {
				return -1, result, &nap.UnsupportedCurrent{Operation: "raw Gloss requires its exact three-register INVVIEW CTAB"}
			}
			parameter = constant.EffectParameters[0]
			if parameter < 0 || parameter >= len(effect.Parameters) {
				return -1, result, errors.New("INVVIEW binding outside effect parameters")
			}
			id := effect.Parameters[parameter].TypeID
			if id < 0 || id >= len(effect.Types) {
				return -1, result, errors.New("INVVIEW binding lost its effect type")
			}
			declared, compiled := effect.Types[id], table.Types[constant.TypeID]
			if declared.Semantic != "INVVIEW" || declared.Class != 2 || declared.Type != 3 ||
				declared.Rows != 4 || declared.Columns != 4 || declared.Elements != 0 ||
				compiled.Class != 3 || compiled.Type != 3 || compiled.Rows != 4 || compiled.Columns != 4 || compiled.Elements != 1 {
				return -1, result, &nap.UnsupportedCurrent{Operation: "raw Gloss requires nonarray INVVIEW matrixRows4x4 and matrixColumns CTAB"}
			}
			result = table
			result.Constants = table.Constants[index : index+1 : index+1]
			found = true
		}
	}
	if !found {
		return -1, result, errors.New("selected raw Gloss VS has no qualified INVVIEW matrix prefix")
	}
	return parameter, result, nil
}

func currentUnitRawSkinTechnique(t *nap.CurrentShaderTechnique) (*currentUnitRawSkinProgram, error) {
	if t != nil && t.Source().EffectSHA256 == currentUnitMechEffectSHA {
		return currentUnitMechRawSkinTechnique(t)
	}
	profile, vs, err := currentUnitRawSkinStages(t)
	if err != nil {
		return nil, err
	}
	if err := profile.readPaletteRange(t, vs); err != nil {
		return nil, err
	}
	return profile, nil
}

func currentUnitRawSkinSelection(selection nap.CurrentShaderSelection) (*currentUnitRawSkinProgram, error) {
	t := selection.Technique
	if !selection.Initialized || t == nil || selection.Declaration == nil {
		return nil, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("raw Unit draw requires completed actual shader Initialize/declaration (initialized=%t technique=%t declaration=%t implementation=%d)", selection.Initialized, t != nil, selection.Declaration != nil, selection.Implementation)}
	}
	if t.Source().EffectSHA256 == currentUnitMechEffectSHA {
		return currentUnitMechRawSkinSelection(selection)
	}
	profile, vs, err := currentUnitRawSkinStages(t)
	if err != nil {
		return nil, err
	}
	profile.selection = selection
	if selection.Palette != (nap.CurrentShaderPalette{Rows: 3}) || !selection.UsesRenderState || selection.UsesLightState {
		return nil, &nap.UnsupportedCurrent{Operation: "raw Unit receiver requires reached semantic35, inherited Ni render state and no inherited light-state suffix"}
	}
	if err := profile.readPaletteRange(t, vs); err != nil {
		return nil, err
	}
	stride, err := selection.Declaration.Stride()
	if err != nil {
		return nil, err
	}
	elements := selection.Declaration.Elements()
	if stride != 48 || len(elements) != 5 {
		return nil, &nap.UnsupportedCurrent{Operation: "raw Unit VS requires its actual FLOAT3/FLOAT3/FLOAT2/W3/D3DCOLOR declaration"}
	}
	expected := map[uint32][2]uint32{0: {0, 2}, 1: {1, 2}, 2: {2, 4}, 3: {3, 2}, 5: {5, 1}}
	for _, element := range elements {
		entry, ok := expected[element.Usage]
		if !ok || element.Semantic != entry[0] || element.Type != entry[1] || element.Method != 0 || element.UsageIndex != 0 {
			return nil, &nap.UnsupportedCurrent{Operation: "raw Unit declaration differs from the selected VS input contract"}
		}
		delete(expected, element.Usage)
	}
	return profile, nil
}

func (p *GeometryResidency) skinProfile(selection nap.CurrentShaderSelection, previous *currentUnitProgram) (*currentUnitRawSkinProgram, error) {
	if silvestris.X2() && previous != nil && previous.pool == p && previous.GeometryProgramReady() && previous.rawSkin != nil && previous.rawSkin.selection == selection {
		return previous.rawSkin, nil
	}
	return currentUnitRawSkinSelection(selection)
}

func (p *GeometryResidency) selectUnitRawProgram(source string, shape *nap.RestShape, selection nap.CurrentShaderSelection, previous *currentUnitProgram) (*currentUnitProgram, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	profile, err := p.skinProfile(selection, previous)
	if err != nil {
		if shape != nil && selection.Technique != nil {
			src := selection.Technique.Source()
			return nil, fmt.Errorf("%s name=%q bones=%d technique=%q fx=%s palette=%+v: %w", source, shape.Name, shape.Bones, src.Technique, src.EffectSHA256, selection.Palette, err)
		}
		return nil, err
	}
	if p.w.textures.catalog == nil {
		return nil, errors.New("selected Unit program has no actual asset catalog")
	}
	library, err := p.w.textures.catalog.EffectLibrarySHA()
	if err != nil {
		return nil, err
	}
	if library != selection.Technique.Source().LibrarySHA256 {
		return nil, errors.New("selected Unit program belongs to another actual FX library")
	}

	fogBefore := p.w.textures.ordinary
	if err := p.w.writeCurrentFogPropertyOff(shape); err != nil {
		return nil, err
	}
	if previous != nil {
		if previous.pool != p || previous.rawSkin == nil || previous.rawSkin.selection.Shader != selection.Shader || previous.rawSkin.selection.Technique != selection.Technique {
			return nil, &nap.UnsupportedCurrent{Operation: "raw Unit draw requires retirement of its previous selected Shader lease"}
		}
		if err := previous.check(); err != nil {
			return nil, err
		}
		matches, err := previous.matchesRetainedMaterial(source, shape)
		if err != nil {
			return previous, err
		}
		if !matches {

			if profile.mech || previous.rawSkin.mech ||
				selection.Technique.Source().EffectSHA256 != "eda14706e6db549e74efa7385dc7f1712e8217294cd80e41babd2cc9d8140cfd" ||
				previous.rawSkin.selection.Technique.Source().EffectSHA256 != "eda14706e6db549e74efa7385dc7f1712e8217294cd80e41babd2cc9d8140cfd" {
				return previous, &nap.UnsupportedCurrent{Operation: currentUnitMaterialChangedReason}
			}
			return previous, &currentDrawAdmissionRefusal{
				Source: source, Object: shape.Object,
				FogStateChanged: fogBefore != p.w.textures.ordinary,
			}
		}
		return previous, nil
	}

	for _, retained := range p.unitPrograms {
		if !retained.immediatePose && !retained.sourceClipped && retained.rawSkin != nil && retained.rawSkin.selection == selection && retained.source == source && retained.shader == shape.Shader {
			if err := retained.check(); err != nil {
				return nil, err
			}
			matches, err := retained.matchesMaterial(shape)
			if err != nil {
				return retained, err
			}
			if matches {
				return retained, nil
			}
		}
	}
	program := &currentUnitProgram{pool: p, source: source, shader: shape.Shader, team: profile.team, rawSkin: profile}
	code, tex, key, err := program.material(shape)
	if err != nil {
		return nil, err
	}
	program.code, program.texture = code, tex
	if err := program.retainNative(); err != nil {
		return nil, err
	}
	program.materialKey, program.hasMaterialKey = key, true
	return program, nil
}

func (p *GeometryResidency) currentSkinCapabilities() (nap.SkinRendererCapabilities, error) {
	if err := p.check(); err != nil {
		return nap.SkinRendererCapabilities{}, err
	}
	receiver, ok := any(p).(interface {
		CurrentSkinCapabilities() (nap.SkinRendererCapabilities, error)
	})
	if !ok {
		return nap.SkinRendererCapabilities{}, &nap.UnsupportedCurrent{Operation: "raw Unit draw requires actual renderer VP/capability observations"}
	}
	return receiver.CurrentSkinCapabilities()
}

func (w *Window) selectCurrentUnitDrawProgram(source string, shape *nap.RestShape, previous *currentUnitProgram) (*currentUnitProgram, UnitProgramSelection, error) {
	selection, selected := shape.CurrentShaderSelection()
	return w.selectCurrentObservedProgram(source, shape, previous, selection, selected, shape.CurrentShader())
}

func (w *Window) selectCurrentObservedProgram(source string, shape *nap.RestShape, previous *currentUnitProgram, selection nap.CurrentShaderSelection, selected bool, shader *nap.CurrentGeometryShader) (*currentUnitProgram, UnitProgramSelection, error) {
	observed := UnitProgramSelection{Selected: selected}
	if selected {
		observed.Initialized, observed.DefaultRequested = selection.Initialized, selection.DefaultRequested
		observed.Implementation, observed.AuthoredImplementation = selection.Implementation, selection.AuthoredImplementation
		observed.HasTechnique, observed.HasDeclaration = selection.Technique != nil, selection.Declaration != nil
	}
	if !selected {
		observed.ShapeBCRead, observed.ShapeBCPresent = true, shader != nil
		if shader != nil {
			descriptor, base := shader.Descriptor()
			observed.DescriptorRead, observed.BaseDescriptor, observed.Descriptor = true, base, descriptor
			if base {
				return nil, observed, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("Unit draw awaits actual factory/library admission for base NiShader %q/%08x", descriptor.Name, descriptor.Implementation)}
			}
		}
		return nil, observed, &nap.UnsupportedCurrent{Operation: "Unit draw requires its actual renderer default/derived program selection"}
	}
	pool, err := w.SharedGeometryResidency()
	if err != nil {
		return nil, observed, err
	}
	program, err := pool.selectUnitRawProgram(source, shape, selection, previous)
	return program, observed, err
}

func (p *GeometryResidency) setCurrentUnitVertexProcessing(requested bool) error {
	if err := p.check(); err != nil {
		return err
	}
	receiver, ok := any(p).(interface{ SetShaderSoftwareVertexProcessing(bool) error })
	if !ok {
		return &nap.UnsupportedCurrent{Operation: "selected unit shader lacks a vertex processing handler"}
	}
	return receiver.SetShaderSoftwareVertexProcessing(requested)
}

func (p *GeometryResidency) currentRawSkinDeclaration(resident *residentUnitSkinPartition, declaration *nap.CurrentShaderDeclaration) error {

	cacheable := silvestris.X2() && declaration != nil && resident != nil && resident.pool == p && resident.native != nil && resident.GeometryReady() && resident.compiled == declaration
	if cacheable && resident.validated == declaration {
		return p.check()
	}
	if err := p.validateRawDeclaration(resident, declaration); err != nil {
		return err
	}
	if cacheable {
		if software, err := declaration.SoftwareVertexProcessingRequested(); err == nil && !software {
			resident.validated = declaration
		}
	}
	return nil
}

func (p *GeometryResidency) validateRawDeclaration(resident nap.GeometryResident, declaration *nap.CurrentShaderDeclaration) error {
	if hasCurrentSkinBasis(declaration) {
		return p.validateSkinBasis(resident, declaration)
	}
	receiver, ok := any(p).(interface {
		ValidateCurrentVertexDeclaration(nap.GeometryResident, *nap.CurrentShaderDeclaration, []CurrentVertexBinding) error
	})
	if !ok {
		return &nap.UnsupportedCurrent{Operation: "raw Unit draw requires the actual retained ArrayMesh declaration/binding receiver"}
	}
	var bindings []CurrentVertexBinding
	for _, element := range declaration.Elements() {
		var slot uint32
		switch element.Usage {
		case 0:
			slot = 0
		case 3:
			slot = 6
		case 5:
			slot = 4
		case 1:
			slot = 7
		case 2:
			slot = 9
		default:
			return &nap.UnsupportedCurrent{Operation: "raw Unit declaration has no actual ArrayMesh carrier"}
		}
		bindings = append(bindings, CurrentVertexBinding{Usage: element.Usage, UsageIndex: element.UsageIndex, ArraySlot: slot})
	}
	if err := receiver.ValidateCurrentVertexDeclaration(resident, declaration, bindings); err != nil {
		return err
	}
	return nil
}

func (p *GeometryResidency) validateRigidRawDeclaration(resident *residentGeometry, declaration *nap.CurrentShaderDeclaration) error {
	if declaration == nil {
		return errors.New("rigid raw draw lacks its selected declaration")
	}
	if software, err := declaration.SoftwareVertexProcessingRequested(); err != nil {
		return err
	} else if software {
		return p.w.RequireVertexExecution(VertexSoftwareProcessing)
	}
	var elements []nap.CurrentShaderVertexElement
	var bindings []CurrentVertexBinding
	for _, element := range liveCurrentVertexElements(declaration.Elements()) {
		slot, ok := map[uint32]uint32{0: 0, 3: 6, 5: 4}[uint32(element.Usage)]
		switch {
		case ok:
			elements = append(elements, element)
			bindings = append(bindings, CurrentVertexBinding{Usage: element.Usage, UsageIndex: element.UsageIndex, ArraySlot: slot})
		case element.Usage != 1 && element.Usage != 2:
			return &nap.UnsupportedCurrent{Operation: "raw Unit declaration has no actual ArrayMesh carrier"}
		}
	}
	actual, err := p.currentVertexInputLayout(resident)
	if err != nil {
		return err
	}
	return validateCurrentVertexBindings(elements, bindings, actual)
}
