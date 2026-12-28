// SPDX-License-Identifier: MIT
package nap

type currentAssetShaderBackend struct{ assets *CurrentAssets }

func (b currentAssetShaderBackend) receiver() (CurrentShaderFactoryBackend, error) {
	if b.assets == nil || b.assets.geometry == nil {
		return nil, unsupportedCurrent("shader factory has no currently attached renderer transport")
	}
	receiver, ok := b.assets.geometry.(CurrentShaderFactoryBackend)
	if !ok {
		return nil, unsupportedCurrent("shader factory requires the current renderer transport receiver")
	}
	return receiver, nil
}

func (b currentAssetShaderBackend) ShaderFactoryState() (CurrentShaderFactoryState, error) {
	receiver, err := b.receiver()
	if err != nil {
		return CurrentShaderFactoryState{}, err
	}
	return receiver.ShaderFactoryState()
}
func (b currentAssetShaderBackend) ShaderParameterUsed(t *CurrentShaderTechnique, index int) (bool, error) {
	receiver, err := b.receiver()
	if err != nil {
		return false, err
	}
	return receiver.ShaderParameterUsed(t, index)
}
func (b currentAssetShaderBackend) SetShaderSoftwareVertexProcessing(value bool) error {
	receiver, err := b.receiver()
	if err != nil {
		return err
	}
	return receiver.SetShaderSoftwareVertexProcessing(value)
}
func (b currentAssetShaderBackend) ResetShaderTextureStages() error {
	receiver, err := b.receiver()
	if err != nil {
		return err
	}
	return receiver.ResetShaderTextureStages()
}
func (b currentAssetShaderBackend) ValidateShaderTechnique(t *CurrentShaderTechnique) (bool, error) {
	receiver, err := b.receiver()
	if err != nil {
		return false, err
	}
	return receiver.ValidateShaderTechnique(t)
}
func (b currentAssetShaderBackend) SetShaderStateManager(t *CurrentShaderTechnique) error {
	receiver, err := b.receiver()
	if err != nil {
		return err
	}
	return receiver.SetShaderStateManager(t)
}

func (b currentAssetShaderBackend) ShaderMaximumVertexStreams() (uint32, error) {
	if b.assets == nil || b.assets.geometry == nil {
		return 0, unsupportedCurrent("vertex layout has no attached renderer")
	}
	receiver, ok := b.assets.geometry.(CurrentShaderDeclarationBackend)
	if !ok {
		return 0, unsupportedCurrent("missing renderer capability provider")
	}
	return receiver.ShaderMaximumVertexStreams()
}
