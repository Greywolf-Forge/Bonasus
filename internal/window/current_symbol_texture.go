// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/nap"

const currentSymbolTextureMissing uint32 = 0x80000010

func applyCurrentSymbolTextureDescriptor(source *nap.CurrentSourceTextureObservation, known bool,
	resolve func(*nap.CurrentSourceTextureObservation) (nap.CurrentShaderTextureObject, error),
	set func(nap.CurrentShaderTextureObject) error) (uint32, error) {
	if !known {
		return 0, unboundCurrentSymbol("texture SOURCE has no completed constructor/Link observation")
	}
	if source == nil {
		return currentSymbolTextureMissing, nil
	}
	value, err := resolve(source)
	if err != nil {
		return 0, err
	}
	if value == nil {
		return 0, unboundCurrentSymbol("nonNULL SOURCE has no qualified renderer lease")
	}
	return 0, set(value)
}
