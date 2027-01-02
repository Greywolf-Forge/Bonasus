// SPDX-License-Identifier: MIT
package nap

type CurrentShaderDrawRasterState struct {
	DepthPresent      bool
	DepthFlags        uint16
	DepthTestFunction uint32
	StencilPresent    bool
	Stencil           NIFStencilPropertyRaw
}

type CurrentShaderDrawMapMetadata struct {
	Enabled, HasTransform bool
	UVSet, Filter, Clamp  uint32
}

func (e CurrentGeometryTextureExecution) readPropertyState(operation string) (*currentPropertyState, error) {
	if err := e.check(); err != nil {
		return nil, err
	}
	return currentPhysicalDrawPropertyState(e.state.node, e.state.acSlot, e.state.ac, operation)
}

func currentPhysicalDrawPropertyState(n *plotCurrentAV, acSlot *currentPropertyStateSlot, ac *currentPropertyState, operation string) (*currentPropertyState, error) {
	properties := n.unitProperties
	if properties == nil || !properties.physical || !properties.prepared || properties.retired ||
		properties.mutation != nil || properties.copyPending != nil || properties.shadowPending != nil {
		return nil, unsupportedCurrent("%s lacks completed physical Properties", operation)
	}
	if acSlot == nil || n.geometryProperties != acSlot || acSlot.value != ac ||
		acSlot.pendingRetain || acSlot.released || ac == nil || ac.terminal || ac.retired || ac.references == 0 {
		return nil, unsupportedCurrent("%s lost its prepared live AC", operation)
	}
	return ac, nil
}

func currentShaderDrawProperty(state *currentPropertyState, slot int, kind string) (currentUnitPropertyRef, bool, error) {
	pointer := &state.slots[slot]
	if pointer.pendingRetain {
		return currentUnitPropertyRef{}, false, unsupportedCurrent("%s draw slot has a pending physical retain", kind)
	}
	ref := pointer.ref
	physical := ref.physicalProperty()
	if physical == nil {
		if ref.present() || ref.texturingPointer != nil {
			return currentUnitPropertyRef{}, false, unsupportedCurrent("%s draw slot is unknown, not NULL", kind)
		}
		return currentUnitPropertyRef{}, false, nil
	}
	if physical.kind != kind || physical.terminal || physical.retired {
		return currentUnitPropertyRef{}, false, unsupportedCurrent("%s draw slot has no live typed property", kind)
	}
	return ref, true, nil
}

func (e CurrentGeometryTextureExecution) FogProperty() (CurrentFogPropertyState, bool, error) {
	if _, err := e.readPropertyState("Fog read"); err != nil {
		return CurrentFogPropertyState{}, false, err
	}
	shape := RestShape{currentFog: currentFogPropertyBindingOf(e.state.node)}
	return shape.CurrentFogProperty()
}

func (e CurrentGeometryTextureExecution) Material() (CurrentMaterialState, bool, error) {
	state, err := e.readPropertyState("Material read")
	if err != nil {
		return CurrentMaterialState{}, false, err
	}
	ref, present, err := currentShaderDrawProperty(state, 3, "NiMaterialProperty")
	if err != nil || !present {
		return CurrentMaterialState{}, present, err
	}
	physical := ref.physicalProperty()
	if physical.material == nil || physical.material.current != physical {
		return CurrentMaterialState{}, false, unsupportedCurrent("Material draw has no physical payload")
	}
	value := *physical.material
	value.current = nil
	return CurrentMaterialState{Value: value, Revision: physical.materialRevision}, true, nil
}

func (e CurrentGeometryTextureExecution) Alpha() (NIFAlphaPropertyRaw, bool, error) {
	state, err := e.readPropertyState("Alpha read")
	if err != nil {
		return NIFAlphaPropertyRaw{}, false, err
	}
	ref, present, err := currentShaderDrawProperty(state, 0, "NiAlphaProperty")
	if err != nil || !present {
		return NIFAlphaPropertyRaw{}, present, err
	}
	physical := ref.physicalProperty()
	if physical.alpha == nil || physical.alpha.current != physical {
		return NIFAlphaPropertyRaw{}, false, unsupportedCurrent("Alpha draw has no physical payload")
	}
	value := *physical.alpha
	value.current = nil
	return value, true, nil
}

func (e CurrentGeometryTextureExecution) Raster() (value CurrentShaderDrawRasterState, err error) {
	state, err := e.readPropertyState("Raster read")
	if err != nil {
		return value, err
	}
	depth, present, err := currentShaderDrawProperty(state, 11, "NiZBufferProperty")
	if err != nil {
		return value, err
	}
	if present {
		raw, err := depth.defaultRasterValue()
		if err != nil {
			return value, err
		}
		if raw.ZBuffer == nil {
			return value, unsupportedCurrent("Raster draw has no qualified ZBuffer value")
		}
		value.DepthPresent, value.DepthFlags, value.DepthTestFunction = true, raw.ZBuffer.Flags, raw.ZBuffer.TestFunction
	}
	stencil, present, err := currentShaderDrawProperty(state, 7, "NiStencilProperty")
	if err != nil {
		return value, err
	}
	if present {
		raw, err := stencil.defaultRasterValue()
		if err != nil {
			return value, err
		}
		if raw.Stencil == nil {
			return value, unsupportedCurrent("Raster draw has no qualified Stencil value")
		}
		value.StencilPresent, value.Stencil = true, *raw.Stencil
	}
	shade, present, err := currentShaderDrawProperty(state, 5, "NiShadeProperty")
	if err != nil {
		return value, err
	}
	if present {
		flat, err := currentFlatShade(shade)
		if err != nil {
			return value, err
		}
		if flat {
			return value, unsupportedCurrent("named shader requires its own flat color outputs")
		}
	}
	return value, nil
}

func (e CurrentGeometryTextureExecution) readMap(slot int) (*NIFTextureDescriptorRaw, bool, error) {
	state, err := e.readPropertyState("Map read")
	if err != nil {
		return nil, false, err
	}
	return currentPhysicalNormalMap(state, slot)
}

func currentPhysicalNormalMap(state *currentPropertyState, slot int) (*NIFTextureDescriptorRaw, bool, error) {
	if slot < 0 {
		return nil, false, unsupportedCurrent("normal Map draw slot is negative")
	}
	ref, present, err := currentShaderDrawProperty(state, 8, "NiTexturingProperty")
	if err != nil || !present {
		return nil, present, err
	}
	property := ref.physicalProperty()
	texturing := property.texturing
	if texturing == nil || texturing.current != property {
		return nil, false, unsupportedCurrent("Map draw has no live physical Texturing payload")
	}
	if property.mapReplacement != nil || property.pendingMap != nil {
		return nil, false, unsupportedCurrent("Map draw has an unfinished physical Map operation")
	}
	if property.normalFreed || int(property.normalCapacity) <= slot || int(property.normalHighWater) <= slot || len(texturing.Textures) <= slot {
		return nil, false, unsupportedCurrent("normal Map%d storage is unknown, not NULL", slot)
	}
	mapping := &texturing.Textures[slot]
	m := mapping.currentMap
	if m == nil {
		if mapping.Enabled || mapping.HasTransform || mapping.sourceObserved || mapping.currentSource != nil {
			return nil, false, unsupportedCurrent("normal Map%d is not a known physical NULL", slot)
		}
		return nil, true, nil
	}
	if !mapping.Enabled || m.terminal || m.retired || m.incomingFor != nil ||
		m.property != property || m.propertySlot != slot || m.shaderSlot || m.kind != 0 {
		return nil, false, unsupportedCurrent("normal Map%d lost its live ordinary physical slot", slot)
	}
	return mapping, true, nil
}

func (e CurrentGeometryTextureExecution) MapMetadata(slot int) (value CurrentShaderDrawMapMetadata, texturingPresent bool, err error) {
	mapping, present, err := e.readMap(slot)
	if err != nil || mapping == nil {
		return value, present, err
	}
	return CurrentShaderDrawMapMetadata{Enabled: mapping.Enabled, HasTransform: mapping.HasTransform,
		UVSet: mapping.UVSet, Filter: mapping.Filter, Clamp: mapping.Clamp}, true, nil
}

func (e CurrentGeometryTextureExecution) SourceTexture(slot int) (*CurrentSourceTextureObservation, bool, error) {
	return e.sourceTexture(slot, nil)
}

func (e CurrentGeometryTextureExecution) DrawSourceTexture(slot int, receiver CurrentDrawTextureReceiver) (*CurrentSourceTextureObservation, bool, error) {
	if receiver == nil {
		return nil, false, unsupportedCurrent("shader texture publication requires its DRAW receiver")
	}
	return e.sourceTexture(slot, receiver)
}

func (e CurrentGeometryTextureExecution) sourceTexture(slot int, receiver CurrentDrawTextureReceiver) (*CurrentSourceTextureObservation, bool, error) {
	mapping, present, err := e.readMap(slot)
	if err != nil {
		return nil, false, err
	}
	if !present || mapping == nil {
		return nil, false, unsupportedCurrent("SOURCE read has no reached physical Map%d", slot)
	}
	if mapping.sourceObserved {
		return nil, false, unsupportedCurrent("physical Map%d exported a frozen SOURCE observation", slot)
	}
	if receiver != nil {
		if err := mapping.prepareCurrentTexturePublication(mapping.currentMap.property, slot, receiver); err != nil {
			return nil, false, err
		}
	}
	return mapping.ObserveCurrentSourceTexture()
}
