// SPDX-License-Identifier: MIT
package gfc

import (
	"math"

	"bonasusx5/internal/nap"
)

type ffontAVTemporary struct {
	value           nap.CurrentAVReference
	pendingTerminal bool
}

func (v *ffontAVTemporary) release() error {
	if v.value.IsNull() {
		return nil
	}
	var err error
	if v.pendingTerminal {
		err = v.value.FinishRelease()
	} else {
		err = v.value.Release()
		if err != nil {

			if count, countErr := v.value.ReferenceCount(); countErr == nil && count == 0 {
				v.pendingTerminal = true
			}
		}
	}
	if err != nil {
		return err
	}
	v.value = nap.CurrentAVReference{}
	v.pendingTerminal = false
	return nil
}

func ffontLoadStore32(value float32) float32 {
	word := math.Float32bits(value)
	if word&0x7f800000 == 0x7f800000 && word&0x007fffff != 0 {
		word |= 0x00400000
	}
	return math.Float32frombits(word)
}

func storeFFontCompanionPosition(base nap.CurrentAVReference, input [3]float32) error {
	x, z := input[0], input[2]
	negativeY := math.Float32frombits(math.Float32bits(ffontLoadStore32(input[1])) ^ 0x80000000)
	if err := base.StoreMeshUpdateLocalTranslation(0, x); err != nil {
		return err
	}
	if err := base.StoreMeshUpdateLocalTranslation(1, z); err != nil {
		return err
	}
	return base.StoreMeshUpdateLocalTranslation(2, negativeY)
}
