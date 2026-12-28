// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"strconv"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/fxscan"
)

type currentEffectLibrary struct {
	source              *assets.EffectLibrary
	registrationProfile assets.EffectRegistrationProfile
	byTechnique         map[string]*currentShaderEffect
	ambiguous           map[string][2]string
	effects             []*currentShaderEffect
	globalFactory       *currentShaderFactory
	globalNext          int
	globalsReady        bool
}
type currentShaderEffect struct {
	file              assets.EffectFile
	compiled          *fxscan.CompiledEffect
	groups            map[string]*currentShaderGroup
	parameterWords    [][]uint32
	textureParameters *currentShaderTextureBank
	techniques        []*CurrentShaderTechnique
	globalLoad        currentShaderGlobalLoad
}
type currentShaderGroup struct {
	implementations       []*currentShaderImplementation
	defaultImplementation *currentShaderImplementation
}
type currentShaderImplementation struct {
	technique     *CurrentShaderTechnique
	shader        *currentShaderState
	bindings      currentShaderBindings
	bindingNext   int
	bindingsReady bool
}

func newCurrentEffectLibrary(source *assets.EffectLibrary) (*currentEffectLibrary, error) {
	if source == nil {
		return nil, fmt.Errorf("shader factory has no mounted effect source")
	}
	files, profile := source.RegistrationFiles()
	library := &currentEffectLibrary{
		source: source, registrationProfile: profile,
		byTechnique: make(map[string]*currentShaderEffect), ambiguous: make(map[string][2]string),
	}
	for _, file := range files {
		effect, err := loadCurrentShaderEffect(file, source.SHA256())
		if err != nil {
			return nil, err
		}
		library.effects = append(library.effects, effect)

		for _, group := range effect.groups {
			for _, implementation := range group.implementations {
				if implementation == nil {
					continue
				}
				name := implementation.technique.source.Technique
				if previous := library.byTechnique[name]; previous != nil && previous != effect {
					library.ambiguous[name] = [2]string{previous.file.Name, file.Name}
					continue
				}
				library.byTechnique[name] = effect
			}
		}
	}
	return library, nil
}

func loadCurrentShaderEffect(file assets.EffectFile, librarySHA string) (*currentShaderEffect, error) {
	parsed, err := fxscan.Parse(file.Bytes())
	if err != nil {
		return nil, fmt.Errorf("decode current effect %s: %w", file.Name, err)
	}
	if parsed.Format != "d3dx9-effect" || parsed.BinaryMetadata == nil || parsed.BinaryMetadata.Compiled == nil {
		return nil, unsupportedCurrent("current effect %s requires its actual effect compiler", file.Name)
	}
	effect := &currentShaderEffect{file: file, compiled: parsed.BinaryMetadata.Compiled, groups: make(map[string]*currentShaderGroup)}
	effect.initializeParameterWords()
	effect.initializeTextureParameters()
	for ordinal := range effect.compiled.Techniques {
		technique, err := newCurrentShaderTechnique(effect.compiled, ordinal, file, librarySHA)
		if err != nil {
			return nil, fmt.Errorf("effect %s technique %d: %w", file.Name, ordinal, err)
		}
		technique.owner = effect
		effect.techniques = append(effect.techniques, technique)
		name := technique.source.Technique
		if technique.description.shaderNamePresent {
			name = technique.description.shaderName
		}
		group := effect.groups[name]
		if group == nil {
			group = &currentShaderGroup{}
			effect.groups[name] = group
		}
		slot := technique.description.implementation

		if slot >= 0xffff {
			return nil, unsupportedCurrent("effect %s implementation %#x requires wrapped uint16 allocation", file.Name, slot)
		}
		if int(slot) >= len(group.implementations) {
			group.implementations = append(group.implementations, make([]*currentShaderImplementation, int(slot)+1-len(group.implementations))...)
		}
		group.implementations[slot] = &currentShaderImplementation{technique: technique}
	}
	return effect, nil
}

func (library *currentEffectLibrary) group(name string) (*currentShaderGroup, error) {
	if pair, unknown := library.ambiguous[name]; unknown {
		return nil, unsupportedCurrent("effect technique %s appears in %s and %s; actual native registration order is required", name, pair[0], pair[1])
	}
	effect := library.byTechnique[name]
	if effect == nil {
		return nil, nil
	}
	return effect.groups[name], nil
}

func currentShaderCacheKey(name string, implementation uint32) string {
	return shaderCString(name) + strconv.FormatInt(int64(int32(implementation)), 10)
}
