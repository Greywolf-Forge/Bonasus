// SPDX-License-Identifier: MIT
package gfc

import (
	"fmt"

	"bonasusx5/internal/native32"
)

var controlRuntimeCallbackOffsets = [...]int{8, 0, 4, 0x10, 0x14, 0x18, 0x1c}

type controlRuntimeTextCallbackRecord struct {
	memory *native32.Allocation
	offset int
}

func (f controlRuntimeTextCallbackRecord) word(offset int) (uint32, error) {
	if f.memory == nil {
		return 0, errControlRuntimeText
	}
	return f.memory.Read32LE(f.offset + offset)
}

func (p *controlRuntimeTextProvider) callbackAt(address uint32) (controlRuntimeTextCallbackRecord, error) {
	if p.callbacks == nil {
		return controlRuntimeTextCallbackRecord{}, errControlRuntimeText
	}
	base, err := p.callbacks.Address32(0)
	if err != nil {
		return controlRuntimeTextCallbackRecord{}, err
	}
	if address < base || uint64(address-base)+0x20 > uint64(p.callbacks.Size()) {
		return controlRuntimeTextCallbackRecord{}, fmt.Errorf("%w: callback address %08x outside actual backing", errControlRuntimeText, address)
	}
	return controlRuntimeTextCallbackRecord{p.callbacks, int(address - base)}, nil
}

type controlRuntimeTextVectorCount struct {
	capacity     bool
	step         uint8
	begin, value uint32
}

func (f *controlRuntimeTextVectorCount) run(p *controlRuntimeTextProvider) error {
	if f.step == 0 {
		value, err := p.memory.Read32LE(0x20)
		if err != nil {
			return err
		}
		f.begin, f.step = value, 1
	}
	if f.step == 1 {
		if f.begin == 0 {
			f.value, f.step = 0, 2
			return nil
		}
		offset := 0x24
		if f.capacity {
			offset = 0x28
		}
		end, err := p.memory.Read32LE(offset)
		if err != nil {
			return err
		}
		f.value, f.step = uint32(int32(end-f.begin)>>5), 2
	}
	return nil
}

type controlRuntimeCallbackCopy struct {
	source, destination controlRuntimeTextCallbackRecord
	part                uint8
}

func (f *controlRuntimeCallbackCopy) run() error {
	for f.part < uint8(len(controlRuntimeCallbackOffsets)) {
		offset := controlRuntimeCallbackOffsets[f.part]
		if err := f.destination.memory.CopyFrom(f.destination.offset+offset, f.source.memory, f.source.offset+offset, 4); err != nil {
			return err
		}
		f.part++
	}
	return nil
}

type controlRuntimeCallbackSnapshot struct {
	input              controlRuntimeTextCallbackRecord
	parts              [7]native32.CapturedBytes
	captured, restored uint8
}

func (f *controlRuntimeCallbackSnapshot) capture() error {
	for f.captured < uint8(len(controlRuntimeCallbackOffsets)) {
		offset := controlRuntimeCallbackOffsets[f.captured]
		value, err := f.input.memory.Capture(f.input.offset+offset, 4)
		if err != nil {
			return err
		}
		f.parts[f.captured] = value
		f.captured++
	}
	return nil
}
func (f *controlRuntimeCallbackSnapshot) restore(destination controlRuntimeTextCallbackRecord) error {
	if f.captured != uint8(len(controlRuntimeCallbackOffsets)) {
		return errControlRuntimeText
	}
	for f.restored < uint8(len(controlRuntimeCallbackOffsets)) {
		offset := controlRuntimeCallbackOffsets[f.restored]
		if err := destination.memory.Restore(destination.offset+offset, f.parts[f.restored]); err != nil {
			return err
		}
		f.restored++
	}
	return nil
}

type controlRuntimeCallbackRange struct {
	position, end uint32
	destination   *native32.Allocation
	offset        int
	copy          *controlRuntimeCallbackCopy
}

func (f *controlRuntimeCallbackRange) run(p *controlRuntimeTextProvider) error {
	for f.position != f.end {
		if f.copy == nil {
			source, err := p.callbackAt(f.position)
			if err != nil {
				return err
			}
			f.copy = &controlRuntimeCallbackCopy{source: source, destination: controlRuntimeTextCallbackRecord{f.destination, f.offset}}
		}
		if err := f.copy.run(); err != nil {
			return err
		}
		f.position += 0x20
		f.offset += 0x20
		f.copy = nil
	}
	return nil
}

type controlRuntimeCallbackMatch struct {
	record, input controlRuntimeTextCallbackRecord
	mode          uint32
	part          uint8
	haveRecord    bool
	value         uint32
	done, matched bool
}

func (f *controlRuntimeCallbackMatch) run() error {
	for !f.done {
		offset := controlRuntimeCallbackOffsets[f.part]
		if !f.haveRecord {
			value, err := f.record.word(offset)
			if err != nil {
				return err
			}
			f.value, f.haveRecord = value, true
		}
		input := f.mode
		if f.part != 0 {
			value, err := f.input.word(offset)
			if err != nil {
				return err
			}
			input = value
		}
		if f.value != input {
			f.done = true
			return nil
		}
		if (offset == 0x10 && f.value == 0) || f.part == 6 {
			f.done, f.matched = true, true
			return nil
		}
		f.part++
		f.haveRecord = false
	}
	return nil
}

type controlRuntimeTextCallbackFind struct {
	input                      controlRuntimeTextCallbackRecord
	step                       uint8
	begin, end, position, mode uint32
	match                      *controlRuntimeCallbackMatch
	done, found                bool
}

func (f *controlRuntimeTextCallbackFind) run(p *controlRuntimeTextProvider) error {
	for !f.done {
		var err error
		switch f.step {
		case 0:
			f.begin, err = p.memory.Read32LE(0x20)
		case 1:
			f.end, err = p.memory.Read32LE(0x24)
		case 2:
			if f.begin == f.end {
				f.done = true
				return nil
			}
			f.mode, err = f.input.word(8)
		case 3:
			f.position = f.begin
		case 4:
			for f.position != f.end {
				if f.match == nil {
					record, e := p.callbackAt(f.position)
					if e != nil {
						return e
					}
					f.match = &controlRuntimeCallbackMatch{record: record, input: f.input, mode: f.mode}
				}
				if e := f.match.run(); e != nil {
					return e
				}
				if f.match.matched {
					f.done, f.found = true, true
					return nil
				}
				f.position += 0x20
				f.match = nil
			}
			f.done = true
			return nil
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}
