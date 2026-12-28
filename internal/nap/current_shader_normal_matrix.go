// SPDX-License-Identifier: MIT
package nap

func (e CurrentGeometryTextureExecution) TexturingApplyMode() (uint32, bool, error) {
	state, err := e.readPropertyState("Texturing ApplyMode read")
	if err != nil {
		return 0, false, err
	}
	ref, present, err := currentShaderDrawProperty(state, 8, "NiTexturingProperty")
	if err != nil || !present {
		return 0, present, err
	}
	property := ref.physicalProperty()
	texturing := property.texturing
	if texturing == nil || texturing.current != property {
		return 0, false, unsupportedCurrent("Texturing ApplyMode has no live physical payload")
	}
	flags, known, err := texturing.CurrentTextureFlags()
	if err != nil {
		return 0, false, err
	}
	if known&0x000e != 0x000e {
		return 0, false, unsupportedCurrent("Texturing ApplyMode bits are unknown")
	}
	return uint32(flags>>1) & 7, true, nil
}

func (e CurrentGeometryTextureExecution) VertexColor() (VertexColorMode, bool, error) {
	state, err := e.readPropertyState("VertexColor read")
	if err != nil {
		return VertexColorMode{}, false, err
	}
	ref, present, err := currentShaderDrawProperty(state, 9, "NiVertexColorProperty")
	if err != nil || !present {
		return VertexColorMode{}, present, err
	}
	value, err := ref.vertexPayload()
	if err != nil {
		return VertexColorMode{}, false, err
	}
	if value == nil {
		return VertexColorMode{}, false, unsupportedCurrent("VertexColor read has no physical payload")
	}
	return *value, true, nil
}

func (e CurrentGeometryTextureExecution) GetNormalTextureMatrix(slot int) (matrix NIFMatrix3Raw, present bool, err error) {
	mapping, _, err := e.readMap(slot)
	if err != nil {
		return matrix, false, err
	}
	return currentNormalTextureMatrix(mapping)
}

func currentNormalTextureMatrix(mapping *NIFTextureDescriptorRaw) (matrix NIFMatrix3Raw, present bool, err error) {
	if err := mapping.checkCurrentTextureTransformPointer(); err != nil {
		return matrix, false, err
	}
	if mapping == nil || !mapping.HasTransform {
		return matrix, false, nil
	}
	if mapping.Transform.currentTextureValue().current.owner != mapping.currentMap {
		return matrix, false, unsupportedCurrent("normal Map transform lost its physical owner")
	}
	matrix, err = mapping.Transform.GetCurrentTextureMatrix()
	return matrix, true, err
}
