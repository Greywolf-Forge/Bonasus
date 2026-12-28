// SPDX-License-Identifier: MIT
package nap

type CurrentNamedRigidDrawObservation struct {
	currentDrawObservation
	shader       *CurrentGeometryShader
	shaderErr    error
	selection    CurrentShaderSelection
	selected     bool
	selectionErr error
}

func (s *CurrentTree) CaptureCurrentNamedRigidDraw(item CurrentDrawObject, eye NIFVec3, basis NIFMatrix3Raw) (*CurrentNamedRigidDrawObservation, error) {
	family := currentDrawFamilyCapture{named: true}
	value, err := s.captureCurrentDefaultDraw(item, eye, basis, &family)
	if err != nil {
		return nil, err
	}
	out := &CurrentNamedRigidDrawObservation{currentDrawObservation: value, shader: family.shader, shaderErr: family.shaderErr}
	out.shape.currentShader = family.shapeShader
	if family.shapeShaderState != nil {
		out.shape.currentShaderState = snapshotCurrentShaderState(family.shapeShaderState)
	}

	if family.shaderErr == nil && family.shader != nil && !family.shader.descriptor {
		state, err := s.currentShaderState(family.shader)
		out.selectionErr = err
		if err == nil {
			out.selection, out.selected = state.selection(), true
		}
	}

	s.captureShaderRoleRow(&out.currentDrawObservation)
	return out, nil
}

func (o *CurrentNamedRigidDrawObservation) GeometryShader() (*CurrentGeometryShader, error) {
	if o == nil {
		return nil, unsupportedCurrent("named rigid shader requires its reached observation")
	}
	return o.shader, o.shaderErr
}
func (o *CurrentNamedRigidDrawObservation) GeometryShaderSelection() (CurrentShaderSelection, bool, error) {
	if o == nil {
		return CurrentShaderSelection{}, false, unsupportedCurrent("named rigid shader selection requires its reached observation")
	}
	if o.shaderErr != nil {
		return CurrentShaderSelection{}, false, o.shaderErr
	}
	if o.selectionErr != nil {
		return CurrentShaderSelection{}, false, o.selectionErr
	}
	return o.selection, o.selected, nil
}
func (o *CurrentNamedRigidDrawObservation) shaderRoleRow() *currentDrawObservation {
	if o == nil {
		return nil
	}
	return &o.currentDrawObservation
}

func (o *CurrentNamedRigidDrawObservation) ShaderParameterSnapshot(technique *CurrentShaderTechnique, index int) (CurrentShaderParameterSnapshot, error) {
	entry, err := o.shaderRoleRow().shaderParameterEntry(index)
	if err != nil {
		return CurrentShaderParameterSnapshot{}, err
	}
	selection, selected, err := o.GeometryShaderSelection()
	if err != nil {
		return CurrentShaderParameterSnapshot{}, err
	}
	return entry.snapshot(selection, selected, technique)
}
func (o *CurrentNamedRigidDrawObservation) ApplyObservedGlobalVector(technique *CurrentShaderTechnique, index int) error {
	return o.shaderRoleRow().applyObservedGlobalVector(technique, index)
}
func (o *CurrentNamedRigidDrawObservation) ApplyObservedGlobalMatrix(technique *CurrentShaderTechnique, index int) error {
	return o.shaderRoleRow().applyObservedGlobalMatrix(technique, index)
}

const CurrentFlagEffectSHA = "107380a2f473616eb30a05d05c30121471cb1b3637b8b9dec9d354f83670a5f2"
