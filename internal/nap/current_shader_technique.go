// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/fxscan"
)

type CurrentShaderTechniqueSource struct {
	LibrarySHA256  string
	EffectSHA256   string
	Effect         assets.Source
	Technique      string
	Ordinal        int
	Implementation uint32
}

type CurrentShaderTechnique struct {
	source       CurrentShaderTechniqueSource
	effect       *fxscan.CompiledEffect
	owner        *currentShaderEffect
	factory      *currentShaderFactory
	description  currentShaderDescription
	passPrograms []currentShaderPassPrograms
}

type currentShaderDescription struct {
	shaderName                                                          string
	shaderNamePresent                                                   bool
	text                                                                string
	implementation, userVersion, bonesPerPartition, nbtMethod           uint32
	usesRenderState, usesLightState, softwareRequired, softwareFallback bool
}
type currentShaderPassPrograms struct {
	vertex, pixel           *fxscan.FXPayload
	vertexError, pixelError error
}

func (t *CurrentShaderTechnique) Source() CurrentShaderTechniqueSource { return t.source }

func (t *CurrentShaderTechnique) SourceParameterUsed(index int) (bool, error) {
	if t == nil {
		return false, unsupportedCurrent("shader dependency query has no technique")
	}
	return fxscan.CompiledParameterUsed(t.effect, t.source.Ordinal, index)
}

func (t *CurrentShaderTechnique) Compiled() (*fxscan.CompiledEffect, int) {
	return t.effect, t.source.Ordinal
}

func (t *CurrentShaderTechnique) PassCount() int {
	if t == nil {
		return 0
	}
	return len(t.passPrograms)
}

func (t *CurrentShaderTechnique) PassPrograms(pass int) (vertex, pixel *fxscan.FXPayload, err error) {
	if t == nil || pass < 0 || pass >= len(t.passPrograms) {
		return nil, nil, unsupportedCurrent("selected shader lacks reached pass %d", pass)
	}
	p := t.passPrograms[pass]
	if p.vertexError != nil {
		return nil, nil, p.vertexError
	}
	if p.pixelError != nil {
		return p.vertex, nil, p.pixelError
	}
	return p.vertex, p.pixel, nil
}

func newCurrentShaderTechnique(effect *fxscan.CompiledEffect, ordinal int, file assets.EffectFile, librarySHA string) (*CurrentShaderTechnique, error) {
	authored := effect.Techniques[ordinal]
	description, err := currentTechniqueAnnotations(effect, authored.Annotations)
	if err != nil {
		return nil, err
	}
	t := &CurrentShaderTechnique{
		source: CurrentShaderTechniqueSource{LibrarySHA256: librarySHA, EffectSHA256: file.SHA256, Effect: file.Source, Technique: shaderCString(authored.Name), Ordinal: ordinal, Implementation: description.implementation},
		effect: effect, description: description,
	}
	for pass := range authored.Passes {
		t.passPrograms = append(t.passPrograms, currentPassPrograms(effect, ordinal, pass))
	}
	return t, nil
}

func currentTechniqueAnnotations(effect *fxscan.CompiledEffect, annotations []fxscan.FXAnnotation) (currentShaderDescription, error) {
	var d currentShaderDescription
	for _, a := range annotations {
		name := shaderAnnotationName(a.Name)
		switch name {
		case "desc", "description", "uihelp", "shadername", "nbtmethod":
			typ := effect.Types[a.TypeID]
			if typ.Type != 4 || typ.Elements != 0 || a.String == nil {
				return d, unsupportedCurrent("shader annotation %s requires its actual GetString conversion", a.Name)
			}
			value := shaderCString(*a.String)
			switch name {
			case "shadername":
				d.shaderName, d.shaderNamePresent = value, true
			case "nbtmethod":
				switch shaderAnnotationName(value) {
				case "ndl", "max":
					d.nbtMethod = 0x1000
				case "ati":
					d.nbtMethod = 0x3000
				default:
					d.nbtMethod = 0
				}
			default:
				d.text = value
			}
		case "implementation", "userversion", "bonesperpartition":
			word, err := currentAnnotationWord(effect, a, 2)
			if err != nil {
				return d, err
			}
			switch name {
			case "implementation":
				d.implementation = word
			case "userversion":
				d.userVersion = word
			case "bonesperpartition":
				d.bonesPerPartition = word
			}
		case "usesnirenderstate", "usesnilightstate", "softwarevprequired", "softwarevpfallback":
			word, err := currentAnnotationWord(effect, a, 1)
			if err != nil {
				return d, err
			}
			switch name {
			case "usesnirenderstate":
				d.usesRenderState = word != 0
			case "usesnilightstate":
				d.usesLightState = word != 0
			case "softwarevprequired":
				d.softwareRequired = word != 0
			case "softwarevpfallback":
				d.softwareFallback = word != 0
			}
		}
	}
	return d, nil
}

func currentAnnotationWord(effect *fxscan.CompiledEffect, a fxscan.FXAnnotation, kind uint32) (uint32, error) {
	t, v := effect.Types[a.TypeID], effect.Values[a.ValueID]
	if t.Type != kind || t.Class != 0 || t.Elements != 0 || len(v.Words) != 1 {
		return 0, unsupportedCurrent("shader annotation %s requires nonliteral GetInt/GetBool conversion", a.Name)
	}
	return v.Words[0], nil
}

func shaderAnnotationName(s string) string {
	b := []byte(shaderCString(s))
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

func currentPassPrograms(effect *fxscan.CompiledEffect, techniqueIndex, passIndex int) currentShaderPassPrograms {
	var out currentShaderPassPrograms
	pass := &effect.Techniques[techniqueIndex].Passes[passIndex]
	for stateIndex, state := range pass.States {
		if state.Operation != 146 && state.Operation != 147 {
			continue
		}
		payload, err := currentShaderStateProgram(effect, techniqueIndex, passIndex, stateIndex)
		if state.Operation == 146 {
			out.vertex, out.vertexError = payload, err
		} else {
			out.pixel, out.pixelError = payload, err
		}
	}
	return out
}

func currentShaderStateProgram(effect *fxscan.CompiledEffect, techniqueIndex, passIndex, stateIndex int) (*fxscan.FXPayload, error) {
	pass := &effect.Techniques[techniqueIndex].Passes[passIndex]
	passName, state := pass.Name, pass.States[stateIndex]

	if (state.Operation == 146 || state.Operation == 147) && state.Index == 0 && len(state.Resources) == 0 &&
		state.TypeID >= 0 && state.TypeID < len(effect.Types) && state.ValueID >= 0 && state.ValueID < len(effect.Values) {
		typ, value := effect.Types[state.TypeID], effect.Values[state.ValueID]
		if value.TypeID == state.TypeID && typ.Type == 2 && typ.Class == 2 && typ.Elements == 0 &&
			typ.Rows == 1 && typ.Columns == 1 && len(value.Words) == 1 && value.Words[0] == 0 &&
			len(value.ObjectIDs) == 0 && len(value.Samplers) == 0 {
			return nil, nil
		}
	}
	if state.Index != 0 || len(state.Resources) != 1 {
		return nil, unsupportedCurrent("effect pass %s requires its actual shader object/state receiver", passName)
	}
	resource := &effect.Resources[state.Resources[0]]
	payload := &resource.Payload
	if resource.Usage == 1 {
		var err error
		payload, err = fxscan.ResolveFXShaderParameterDefault(effect, techniqueIndex, passIndex, stateIndex)
		if err != nil {
			return nil, unsupportedCurrent("effect pass %s requires its actual shader parameter receiver: %v", passName, err)
		}
	} else if resource.Usage != 0 {
		return nil, unsupportedCurrent("effect pass %s requires parameter/expression-selected shader state", passName)
	}
	if payload.Size == 0 {
		return nil, nil
	}
	want := "vs"
	if state.Operation == 147 {
		want = "ps"
	}
	if payload.Shader == nil || payload.Shader.Stage != want {
		return nil, fmt.Errorf("effect pass %s has no decoded %s function", passName, want)
	}
	return payload, nil
}
