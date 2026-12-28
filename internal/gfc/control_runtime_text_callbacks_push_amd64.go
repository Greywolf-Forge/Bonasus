// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"

	"bonasusx5/internal/native32"
)

type controlRuntimeTextPush struct {
	input                       controlRuntimeTextCallbackRecord
	step                        uint8
	queries                     [9]controlRuntimeTextVectorCount
	fast, done, aborted         bool
	position, index, begin, end uint32
	capacity, newBase, out      uint32
	snapshot                    controlRuntimeCallbackSnapshot
	copy                        *controlRuntimeCallbackCopy
	prefix, suffix              *controlRuntimeCallbackRange
	allocated, old              *native32.Allocation
	allocEntered, allocReturned bool
	allocError                  error
	freeBegin                   uint32
	freeJoined                  bool
	committing                  bool
}

func (f *controlRuntimeTextPush) run(p *controlRuntimeTextProvider) error {
	if f.aborted {
		return errors.New("callback push was aborted after refusal")
	}
	for !f.done {
		var err error
		switch f.step {
		case 0:
			err = f.queries[0].run(p)
		case 1:
			f.queries[1].capacity = true
			err = f.queries[1].run(p)
		case 2:
			f.fast = f.queries[0].value < f.queries[1].value
		case 3:
			f.position, err = p.memory.Read32LE(0x24)
		case 4:
			if !f.fast {
				f.step = 10
				continue
			}
			if f.copy == nil {
				destination, e := p.callbackAt(f.position)
				if e != nil {
					return e
				}
				f.copy = &controlRuntimeCallbackCopy{source: f.input, destination: destination}
			}
			err = f.copy.run()
		case 5:
			err = p.word(0x24, f.position+0x20)
		case 6:
			f.done = true
			return nil
		case 10:
			err = f.queries[2].run(p)
		case 11:
			if f.queries[2].value == 0 {
				f.index = 0
			} else {
				begin, e := p.memory.Read32LE(0x20)
				if e != nil {
					return e
				}
				f.index = uint32(int32(f.position-begin) >> 5)
			}
		case 12:
			f.snapshot.input = f.input
			err = f.snapshot.capture()
		case 13:
			f.queries[3].capacity = true
			err = f.queries[3].run(p)
		case 14:
			err = f.queries[4].run(p)
		case 15:
			if uint32(0x07ffffff)-f.queries[4].value < 1 {
				return errors.New("appending a text callback would exceed the list size limit")
			}
		case 16:
			err = f.queries[5].run(p)
		case 17:
			if f.queries[3].value >= f.queries[5].value+1 {
				f.step = 40
				continue
			}
			capacity := f.queries[3].value
			half := capacity >> 1
			if uint32(0x07ffffff)-half < capacity {
				f.capacity = 0
			} else {
				f.capacity = capacity + half
			}
		case 18:
			err = f.queries[6].run(p)
		case 19:
			if f.capacity >= f.queries[6].value+1 {
				f.step = 21
				continue
			}
		case 20:
			err = f.queries[7].run(p)
			if err == nil {
				f.capacity = f.queries[7].value + 1
			}
		case 21:
			if f.capacity == 0 || f.capacity > 0x07ffffff {
				return errors.New("callback capacity exceeds the reached source allocation span")
			}
			if f.allocEntered && !f.allocReturned {
				return errors.New("callback list allocation has not returned")
			}
			if !f.allocEntered {
				f.allocEntered = true
				func() {
					defer func() {
						if cause := recover(); cause != nil {
							f.allocError = fmt.Errorf("callback list allocation interrupted: %v", cause)
						}
					}()
					f.allocated, f.allocError = p.storage.allocateList(f.capacity << 5)
					f.allocReturned = true
				}()
			}
			if f.allocError != nil {
				return f.allocError
			}
			if f.allocated == nil {
				return errors.New("throwing callback-list allocator returned NULL")
			}
		case 22:
			f.newBase, err = f.allocated.Address32(0)
			if err == nil && uint64(f.allocated.Size()) < uint64(f.capacity)<<5 {
				return errors.New("callback-list allocation did not supply its requested span")
			}
		case 23:
			f.begin, err = p.memory.Read32LE(0x20)
		case 24:
			if f.prefix == nil {
				f.prefix = &controlRuntimeCallbackRange{position: f.begin, end: f.position, destination: f.allocated}
			}
			err = f.prefix.run(p)
		case 25:
			err = f.snapshot.restore(controlRuntimeTextCallbackRecord{f.allocated, f.prefix.offset})
		case 26:
			f.end, err = p.memory.Read32LE(0x24)
		case 27:
			if f.suffix == nil {
				f.suffix = &controlRuntimeCallbackRange{position: f.position, end: f.end, destination: f.allocated, offset: f.prefix.offset + 0x20}
			}
			err = f.suffix.run(p)
		case 28:
			err = f.queries[8].run(p)
		case 29:
			f.begin, err = p.memory.Read32LE(0x20)
		case 30:
			if f.begin == 0 {
				f.step = 34
				continue
			}
			f.end, err = p.memory.Read32LE(0x24)
		case 31:

			if f.end < f.begin || (f.end-f.begin)&31 != 0 {
				return errors.New("callback retirement reached a nonterminating or wrapping address range")
			}
		case 32:
			f.freeBegin, err = p.memory.Read32LE(0x20)
		case 33:
			if !f.freeJoined {
				if f.freeBegin != 0 {
					if p.callbacks == nil {
						return errControlRuntimeText
					}
					base, e := p.callbacks.Address32(0)
					if e != nil {
						return e
					}
					if base != f.freeBegin {
						return errors.New("callback free operand has no bound physical owner")
					}
					f.old = p.callbacks
				}
				f.freeJoined = true
			}
			err = p.storage.freeList(f.old)
			if err == nil {
				f.committing = true
			}
		case 34:
			f.committing = true
			err = p.word(0x28, f.newBase+(f.capacity<<5))
		case 35:
			err = p.word(0x24, f.newBase+((f.queries[8].value+1)<<5))
		case 36:
			err = p.word(0x20, f.newBase)
			if err == nil {
				p.callbacks = f.allocated
			}
		case 37:
			begin, e := p.memory.Read32LE(0x20)
			if e != nil {
				return e
			}
			f.out = begin + (f.index << 5)
			f.done = true
			return nil
		case 40:

			f.end, err = p.memory.Read32LE(0x24)
		case 41:
			if f.end != f.position {
				return errors.New("callback producer reached a non-append insertion position")
			}
			if f.copy == nil {
				destination, e := p.callbackAt(f.end)
				if e != nil {
					return e
				}
				f.copy = &controlRuntimeCallbackCopy{destination: destination}
			}
			err = f.snapshot.restore(f.copy.destination)
		case 42:
			f.end, err = p.memory.Read32LE(0x24)
		case 43:
			err = p.word(0x24, f.end+0x20)
			if err == nil {
				f.committing = true
			}
		case 44:
			end, e := p.memory.Read32LE(0x24)
			if e != nil {
				return e
			}
			if end-0x20 != f.position {
				return errors.New("callback append reached a nonempty trailing assignment")
			}
			f.step = 37
			continue
		}
		if err != nil {
			return err
		}
		f.step++
	}
	return nil
}

func (f *controlRuntimeTextPush) abort(p *controlRuntimeTextProvider) error {
	if f.aborted {
		return nil
	}
	if f.done || f.committing {
		return errors.New("callback push must finish its entered commit")
	}
	if f.allocEntered && !f.allocReturned {
		return errors.New("callback allocation result remains unknown")
	}
	if f.allocated != nil {
		if err := p.storage.freeList(f.allocated); err != nil {
			return err
		}
		f.allocated = nil
	}
	f.aborted = true
	return nil
}
