// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentShaderFactoryState struct {
	RequestedSoftware bool
	SoftwareAvailable bool
	MixedProcessing   bool
}

type CurrentShaderDeclarationBackend interface {
	ShaderMaximumVertexStreams() (uint32, error)
}

type CurrentShaderFactoryBackend interface {
	CurrentShaderDeclarationBackend
	ShaderFactoryState() (CurrentShaderFactoryState, error)
	ShaderParameterUsed(*CurrentShaderTechnique, int) (bool, error)
	SetShaderSoftwareVertexProcessing(bool) error
	ResetShaderTextureStages() error
	ValidateShaderTechnique(*CurrentShaderTechnique) (bool, error)
	SetShaderStateManager(*CurrentShaderTechnique) error
}

type currentShaderFactory struct {
	backend    CurrentShaderFactoryBackend
	library    *currentEffectLibrary
	cached     map[string]*currentShaderState
	assignment *currentShaderAssignment
	globals    map[string]*currentShaderGlobal

	observedGlobals map[string]currentShaderGlobalObservedEntry
}

func newCurrentShaderFactory(library *currentEffectLibrary, backend CurrentShaderFactoryBackend) (*currentShaderFactory, error) {
	if library == nil || backend == nil {
		return nil, errors.New("CURRENT shader factory requires its actual library and renderer")
	}
	f, err := newEmptyCurrentShaderFactory(backend)
	if err != nil {
		return nil, err
	}
	f.library = library
	if err := f.initializeGlobalLibrary(); err != nil {
		return f, err
	}
	return f, nil
}

func newEmptyCurrentShaderFactory(backend CurrentShaderFactoryBackend) (*currentShaderFactory, error) {
	if backend == nil {
		return nil, errors.New("CURRENT shader factory requires its actual renderer")
	}
	return &currentShaderFactory{backend: backend, cached: make(map[string]*currentShaderState)}, nil
}

func (f *currentShaderFactory) get(name string, implementation uint32) (*currentShaderState, error) {
	if f == nil || f.backend == nil {
		return nil, nil
	}
	name = shaderCString(name)
	if name == "" {
		return nil, nil
	}
	key := currentShaderCacheKey(name, implementation)
	if len(key) >= 0x104 {
		return nil, unsupportedCurrent("shader request requires its truncated 260-byte native cache key")
	}
	if shader := f.cached[key]; shader != nil {
		return shader, nil
	}
	if f.library == nil || !f.library.globalsReady {
		return nil, unsupportedCurrent("CURRENT shader factory library registration is not complete")
	}
	group, err := f.library.group(name)
	if err != nil || group == nil {
		return nil, err
	}
	shader, err := f.selectGroup(group, implementation)
	if err != nil || shader == nil {
		return shader, err
	}
	if !shader.identity.namePresent {
		return nil, unsupportedCurrent("factory result requires native NULL-name cache formatting")
	}
	key = currentShaderCacheKey(shader.identity.name, implementation)
	if len(key) >= 0x104 {
		return nil, unsupportedCurrent("factory result requires its truncated native cache key")
	}
	f.cached[key] = shader
	return shader, nil
}

func (f *currentShaderFactory) selectGroup(group *currentShaderGroup, request uint32) (*currentShaderState, error) {
	if uint64(request) < uint64(len(group.implementations)) {
		if descriptor := group.implementations[request]; descriptor != nil {
			return f.instantiate(descriptor)
		}
	}
	if descriptor := group.defaultImplementation; descriptor != nil {
		return descriptor.shader, nil
	}

	for _, descriptor := range group.implementations {
		if descriptor == nil {
			continue
		}
		shader, err := f.instantiate(descriptor)
		if err != nil {
			return nil, err
		}
		if shader != nil {
			group.defaultImplementation = descriptor
			shader.implementation = ^uint32(0)
			return shader, nil
		}
	}
	return nil, nil
}

func (f *currentShaderFactory) instantiate(descriptor *currentShaderImplementation) (*currentShaderState, error) {
	if descriptor.shader != nil {
		return descriptor.shader, nil
	}
	t := descriptor.technique
	if t == nil {
		return nil, nil
	}

	bindings, err := f.bindings(descriptor)
	if err != nil {
		return nil, err
	}
	palette, err := f.palette(t, bindings)
	if err != nil {
		return nil, err
	}
	state, err := f.backend.ShaderFactoryState()
	if err != nil {
		return nil, err
	}
	original, chosen, restore := state.RequestedSoftware, state.RequestedSoftware, false
	d := t.description
	if d.softwareRequired {
		if !state.SoftwareAvailable {
			return nil, nil
		}
		if !chosen {
			if !state.MixedProcessing {
				return nil, nil
			}
			if err := f.backend.SetShaderSoftwareVertexProcessing(true); err != nil {
				return nil, err
			}
			chosen, restore = true, true
		}
	} else if d.softwareFallback && chosen {
		if !state.MixedProcessing {
			return nil, nil
		}
		if err := f.backend.SetShaderSoftwareVertexProcessing(false); err != nil {
			return nil, err
		}
		chosen, restore = false, true
	}
	if err := f.backend.ResetShaderTextureStages(); err != nil {

		return nil, err
	}
	valid, err := f.backend.ValidateShaderTechnique(t)
	if err != nil {
		return nil, err
	}
	if !valid && d.softwareFallback && state.MixedProcessing {
		if err := f.backend.SetShaderSoftwareVertexProcessing(true); err != nil {
			return nil, err
		}
		chosen, restore = true, !original
		valid, err = f.backend.ValidateShaderTechnique(t)
		if err != nil {
			return nil, err
		}
	}
	if restore {
		if err := f.backend.SetShaderSoftwareVertexProcessing(original); err != nil {
			return nil, err
		}
	}
	if !valid {
		return nil, nil
	}
	if err := f.backend.SetShaderStateManager(t); err != nil {
		return nil, err
	}
	name := t.source.Technique
	if d.shaderNamePresent {
		name = d.shaderName
	}
	name = shaderCString(name)

	shader := &currentShaderState{factory: f, technique: t}
	shader.identity = &CurrentGeometryShader{current: &currentGeometryShaderLifetime{derived: shader}}

	if err := descriptor.setShader(shader); err != nil {
		return nil, err
	}
	if err := shader.identity.generatedRawName(name); err != nil {
		return nil, err
	}
	shader.implementation, shader.authoredImplementation = d.implementation, d.implementation
	shader.softwareRequested = chosen
	shader.palette, shader.hasTime = palette, bindings.hasTime
	return shader, nil
}

type currentShaderBinding struct {
	parameter int
	semantic  uint32
	elements  uint32
}
type currentShaderBindings struct {
	used    []currentShaderBinding
	hasTime bool
}

func (f *currentShaderFactory) bindings(descriptor *currentShaderImplementation) (currentShaderBindings, error) {
	if descriptor.bindingsReady {
		return descriptor.bindings, nil
	}
	t := descriptor.technique
	for descriptor.bindingNext < len(t.effect.Parameters) {
		index := descriptor.bindingNext
		parameter := t.effect.Parameters[index]
		used, err := f.bindingParameterUsed(t, index)
		if err != nil {
			return descriptor.bindings, err
		}
		if used {
			typ := t.effect.Types[parameter.TypeID]
			semantic, err := currentFactorySemantic(typ.Semantic)
			if err != nil {
				return descriptor.bindings, err
			}
			descriptor.bindings.used = append(descriptor.bindings.used, currentShaderBinding{parameter: index, semantic: semantic, elements: typ.Elements})
			descriptor.bindings.hasTime = descriptor.bindings.hasTime || semantic >= 0x52 && semantic <= 0x56
		}
		descriptor.bindingNext++
	}
	descriptor.bindingsReady = true
	return descriptor.bindings, nil
}

type CurrentShaderPalette struct {
	Rows       uint32
	BoneMatrix bool
}

func (f *currentShaderFactory) palette(t *CurrentShaderTechnique, bindings currentShaderBindings) (CurrentShaderPalette, error) {

	if t.description.bonesPerPartition == 0 {
		return CurrentShaderPalette{}, nil
	}
	out := CurrentShaderPalette{Rows: 4}
	if len(bindings.used) == 0 {
		return out, nil
	}
	var last currentShaderBinding
	for _, parameter := range bindings.used {
		last = parameter
		if parameter.semantic < 0x21 || parameter.semantic > 0x24 || t.description.bonesPerPartition > parameter.elements {
			continue
		}
		used, err := f.backend.ShaderParameterUsed(t, parameter.parameter)
		if err != nil {
			return out, err
		}
		if used {
			break
		}
	}
	switch last.semantic {
	case 0x21:
		out.Rows, out.BoneMatrix = 3, true
	case 0x22:
		out.Rows, out.BoneMatrix = 4, true
	case 0x23:
		out.Rows, out.BoneMatrix = 3, false
	case 0x24:
		out.Rows, out.BoneMatrix = 4, false
	}
	return out, nil
}
