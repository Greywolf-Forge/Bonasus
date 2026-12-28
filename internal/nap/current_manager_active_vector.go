// SPDX-License-Identifier: MIT
package nap

import "math"

type currentManagerActiveVector struct {
	cells        []CurrentControllerSequenceSlot
	count        uint32
	pending      *currentManagerActiveAppend
	retiring     bool
	releaseIndex int
}
type currentManagerActiveAppend struct {
	value   CurrentControllerSequenceReference
	growth  *currentManagerActiveGrowth
	index   uint32
	counted bool
}
type currentManagerActiveGrowth struct {
	cells        []CurrentControllerSequenceSlot
	copyIndex    uint32
	releaseIndex int
	copying      bool
}

func (v *currentManagerActiveVector) appendNative(value CurrentControllerSequenceReference) error {
	if v.retiring || v.count > uint32(len(v.cells)) {
		return unsupportedCurrent("native Manager active append has no consistent live backing")
	}
	frame := v.pending
	if frame == nil {
		frame = &currentManagerActiveAppend{value: value}
		v.pending = frame
		if v.count == uint32(len(v.cells)) {
			capacity := uint64(len(v.cells)) * 2
			if capacity == 0 {
				capacity = 1
			}
			if capacity > (math.MaxUint32-4)/4 {
				return unsupportedCurrent("native active vector allocation exceeds its reached32-bit byte extent")
			}
			frame.growth = &currentManagerActiveGrowth{cells: make([]CurrentControllerSequenceSlot, int(capacity)),
				releaseIndex: len(v.cells) - 1, copying: true}
		}
	} else if frame.value != value {
		return unsupportedCurrent("native active append retains an unfinished different caller")
	}
	if growth := frame.growth; growth != nil {
		if growth.copying {
			for growth.copyIndex < v.count {
				j := growth.copyIndex
				if j >= uint32(len(v.cells)) || j >= uint32(len(growth.cells)) {
					return unsupportedCurrent("native active grow lost its actual allocation extent")
				}
				if err := growth.cells[j].Set(v.cells[j].Borrow()); err != nil {
					return err
				}
				growth.copyIndex++
			}
			growth.copying = false
		}
		for growth.releaseIndex >= 0 {
			if err := v.cells[growth.releaseIndex].slot.releaseMember(); err != nil {
				return err
			}
			growth.releaseIndex--
		}
		v.cells = growth.cells
		frame.growth = nil
	}
	if !frame.counted {
		frame.index = v.count
		if frame.index >= uint32(len(v.cells)) {
			return unsupportedCurrent("native active append lacks its allocated destination cell")
		}
		v.count++
		frame.counted = true
	}
	if err := v.cells[frame.index].Set(value); err != nil {
		return err
	}
	v.pending = nil
	return nil
}

func (v *currentManagerActiveVector) releaseBacking() error {
	if v.pending != nil {
		return unsupportedCurrent("native active vector terminal retains an unfinished append/growth local")
	}
	if !v.retiring {
		v.retiring, v.releaseIndex = true, len(v.cells)-1
	}
	for v.releaseIndex >= 0 {
		if err := v.cells[v.releaseIndex].slot.releaseMember(); err != nil {
			return err
		}
		v.releaseIndex--
	}
	v.cells = nil
	return nil
}
