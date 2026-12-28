// SPDX-License-Identifier: MIT
package nap

import "bonasusx5/internal/pc24"

func fillCurrentFloatTCB(keys []KFKey, derivedWords *[]currentFloatTCB, derivedKnown *[]uint8) error {
	*derivedWords = make([]currentFloatTCB, len(keys))
	*derivedKnown = make([]uint8, len(keys))
	if len(keys) < 2 {
		return nil
	}

	fillFinite := func(index int, field string, values ...float32) error {
		for _, value := range values {
			if !finite32(value) {
				return unsupportedCurrent("SOURCE Float TCB Fill key %d %s requires qualified consumed arithmetic", index, field)
			}
		}
		return nil
	}
	for index := range keys {
		key := &keys[index]
		previous, next := float32(0), float32(0)
		left, right := float32(1), float32(1)
		switch index {
		case 0:
			next = keys[1].Value[0]
			if err := fillFinite(index, "first endpoint values", key.Value[0], next); err != nil {
				return err
			}
			previous = float32(pc24.Sub(pc24.Add(float64(key.Value[0]), float64(key.Value[0])), float64(next)))
			if err := fillFinite(index, "first endpoint previous spill", previous); err != nil {
				return err
			}
		case len(keys) - 1:
			previous = keys[index-1].Value[0]
			if err := fillFinite(index, "last endpoint values", key.Value[0], previous); err != nil {
				return err
			}
			next = float32(pc24.Sub(pc24.Add(float64(key.Value[0]), float64(key.Value[0])), float64(previous)))
			if err := fillFinite(index, "last endpoint next spill", next); err != nil {
				return err
			}
		default:

			if err := fillFinite(index, "right Time operands", keys[index+1].Time, key.Time); err != nil {
				return err
			}
			right = float32(pc24.Sub(float64(keys[index+1].Time), float64(key.Time)))
			if err := fillFinite(index, "right Time spill", right); err != nil {
				return err
			}
			if err := fillFinite(index, "left Time operands", key.Time, keys[index-1].Time); err != nil {
				return err
			}
			left = float32(pc24.Sub(float64(key.Time), float64(keys[index-1].Time)))
			if err := fillFinite(index, "left Time spill", left); err != nil {
				return err
			}
			previous, next = keys[index-1].Value[0], keys[index+1].Value[0]
		}

		if err := fillFinite(index, "left Value operands", key.Value[0], previous); err != nil {
			return err
		}
		if err := fillFinite(index, "right Value operands", next, key.Value[0]); err != nil {
			return err
		}
		if err := fillFinite(index, "B/T/C operands", key.TCB[2], key.TCB[0], key.TCB[1]); err != nil {
			return err
		}
		derived := deriveCurrentFloatTCB(key, previous, next, left, right)
		if err := fillFinite(index, "incoming+14 store", derived.incoming); err != nil {
			return err
		}
		(*derivedWords)[index].incoming = derived.incoming
		(*derivedKnown)[index] |= 1
		if err := fillFinite(index, "outgoing+18 store", derived.outgoing); err != nil {
			return err
		}
		(*derivedWords)[index].outgoing = derived.outgoing
		(*derivedKnown)[index] |= 2
	}
	return nil
}
