// SPDX-License-Identifier: MIT
package nap

type CurrentShaderDrawCamera struct {
	Eye                           [3]float32
	Basis                         [9]float32
	Frustum                       [6]float32
	PerspectiveKnown, Perspective bool
}

type CurrentShaderDrawBackend interface {
	ShaderDraw(CurrentShaderParameterRequest, CurrentShaderDrawCamera) (*CurrentShaderParameterResult, error)
}

func (a *CurrentAssets) ExecuteCurrentShaderDraw(request CurrentShaderParameterRequest, camera CurrentShaderDrawCamera) (*CurrentShaderParameterResult, error) {
	if a == nil || a.shaderFactory == nil {
		return request.Apply(func(CurrentShaderDrawRole) error { return nil })
	}
	if a.geometry == nil {
		return nil, unsupportedCurrent("shader draw has no currently attached renderer transport")
	}
	receiver, ok := a.geometry.(CurrentShaderDrawBackend)
	if !ok {
		return nil, unsupportedCurrent("shader draw requires the current serialized renderer receiver")
	}
	return receiver.ShaderDraw(request, camera)
}
