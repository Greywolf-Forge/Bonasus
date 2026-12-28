// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type currentSourceMemoryBuffer struct {
	data  []byte
	freed bool
}
type currentSourceMemoryWriter struct {
	buffer                 *currentSourceMemoryBuffer
	length, capacity       uint32
	transferred, destroyed bool
}

func newCurrentSourceMemoryWriter() *currentSourceMemoryWriter {
	return &currentSourceMemoryWriter{buffer: &currentSourceMemoryBuffer{data: make([]byte, 1024)}, capacity: 1024}
}

func (w *currentSourceMemoryWriter) Write(value []byte) (int, error) {
	if w == nil || w.destroyed || w.buffer == nil || w.buffer.freed {
		return 0, errors.New("SOURCE memory writer has no live allocation")
	}
	if w.capacity == 0 {
		return 0, nil
	}
	if uint64(w.length)+uint64(len(value)) > math.MaxUint32 {
		return 0, unsupportedCurrent("SOURCE memory write reached unqualified DWORD length wrap")
	}
	requested := uint32(len(value))
	free := w.capacity - w.length
	if requested > free {
		capacity := uint64(w.capacity) * 2
		if uint64(requested) > uint64(w.capacity)+uint64(free) {
			capacity = uint64(w.length) + uint64(requested)
		}
		if capacity > math.MaxUint32 {
			return 0, unsupportedCurrent("SOURCE memory growth reached unqualified DWORD capacity wrap")
		}
		fresh := &currentSourceMemoryBuffer{data: make([]byte, int(capacity))}
		copy(fresh.data, w.buffer.data[:w.length])
		w.buffer.freed = true
		w.buffer, w.capacity = fresh, uint32(capacity)
	}
	copy(w.buffer.data[w.length:w.length+requested], value)
	w.length += requested
	return len(value), nil
}
func (w *currentSourceMemoryWriter) transfer() (*currentSourceMemoryBuffer, uint32, error) {
	if w == nil || w.destroyed || w.buffer == nil || w.buffer.freed || w.transferred {
		return nil, 0, errors.New("SOURCE memory transfer requires its live untransferred writer")
	}
	w.transferred = true
	return w.buffer, w.length, nil
}
func (w *currentSourceMemoryWriter) destroy() {
	if w == nil || w.destroyed {
		return
	}
	if w.capacity != 0 && !w.transferred && w.buffer != nil {
		w.buffer.freed = true
	}
	w.destroyed = true
}
func (b *currentSourceMemoryBuffer) free() error {
	if b == nil || b.freed {
		return errors.New("SOURCE memory caller has no freeable buffer")
	}
	b.freed = true
	return nil
}
