// SPDX-License-Identifier: MIT
package nap

import "errors"

func (b *currentBlend) nativeCloneManaged() (*currentBlend, error) {
	if b == nil || b.flags&1 == 0 {
		return nil, errors.New("CURRENT native managed blend clone requires a managed bank")
	}
	result := newCurrentBlend(uint8(len(b.slots)))
	result.flags, result.threshold = b.flags, b.threshold

	result.floatValue, result.boolValue = b.floatValue, b.boolValue
	result.pointValue, result.pointHas = b.pointValue, b.pointHas
	result.colorValue, result.colorHas = b.colorValue, b.colorHas
	return result, nil
}
