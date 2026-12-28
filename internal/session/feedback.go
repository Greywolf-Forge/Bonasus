//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdint.h>
*/
import "C"
import (
	"bonasusx5/internal/platform"
	"errors"
	"runtime/cgo"
	"sort"
)

func (h *services) dirtyBits() []int32 {
	bits := make([]int32, 0, len(h.interfaceBits))
	for bit := range h.interfaceBits {
		bits = append(bits, bit)
	}
	sort.Slice(bits, func(i, j int) bool { return bits[i] < bits[j] })
	return bits
}

//export x5_interface_dirty
func x5_interface_dirty(token C.uintptr_t, bit, set, value C.int32_t) C.int {
	h := cgo.Handle(token).Value().(*services)
	if h.tid != platform.ThreadID() || !h.opened || h.closed {
		h.fail(errors.New("SDK dirty flag outside owner"))
		return 0
	}
	if set != 0 {
		h.setDirty(int32(bit), value != 0)
	}
	if h.interfaceBits[int32(bit)] {
		return 1
	}
	return 0
}

func (h *services) setDirty(bit int32, value bool) {
	if value && (bit == 20 || bit == 21) {
		h.entities.infoDirtyWrites[bit-20]++
	}
	if bit == 21 {
		h.plots.centerUnitCurrent = false
	}
	if !value {
		delete(h.interfaceBits, bit)
		return
	}
	if h.interfaceBits == nil {
		h.interfaceBits = make(map[int32]bool)
	}
	h.interfaceBits[bit] = true
}
