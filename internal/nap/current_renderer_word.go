// SPDX-License-Identifier: MIT
package nap

func (a *CurrentAssets) SetRendererWord3E4(value uint32) error {
	if a == nil {
		return unsupportedCurrent("renderer word store lacks CurrentAssets")
	}
	receiver, ok := a.geometry.(interface{ SetRendererWord3E4(uint32) error })
	if !ok {
		return unsupportedCurrent("reached NiRenderer v58 requires its actual serialized word receiver")
	}
	return receiver.SetRendererWord3E4(value)
}
