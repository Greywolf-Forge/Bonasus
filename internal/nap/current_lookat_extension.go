// SPDX-License-Identifier: MIT
package nap

import "fmt"

func (a *CurrentAssets) copyUnboundKFAims(file string, source, clone *currentControllerSequence) error {
	var copied int
	for i := range clone.blocks {
		old := source.blocks[i].input.value.interpolator
		if old == nil || old.lookAt == nil || old.lookAt.aim != nil || old.lookAt.rawName == nil {
			continue
		}
		next := clone.blocks[i].input.value.interpolator
		src, err := old.liveLookAtBody()
		if err != nil {
			return err
		}
		dst, err := next.liveLookAtBody()
		if err != nil {
			return err
		}
		if !old.loaded || !next.loaded || src.namePending || dst.namePending || old == next {
			return unsupportedCurrent("unbound KF LookAt #%d lacks an independent completed copy", old.record)
		}
		if dst.aim != nil || dst.rawName != nil {
			continue
		}
		n, err := src.rawName.strlen()
		if err != nil {
			return err
		}
		if n == 0 || n+1 != src.rawName.capacity {
			continue
		}
		err = setCurrentRawCString(&dst.rawName, src.rawName)
		dst.observeRawName(err != nil)
		if err != nil {
			return err
		}
		copied++
	}
	if copied != 0 {
		a.extendedNAP(fmt.Sprintf("Bonasus extension: %q copied %d unbound LookAt target names for palette lookup", file, copied))
	}
	return nil
}
