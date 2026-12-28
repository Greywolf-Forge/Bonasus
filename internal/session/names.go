//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "names.h"
*/
import "C"
import (
	"bonasusx5/internal/platform"
	"errors"
	"math"
	"runtime/cgo"
	"unsafe"
)

//export x5_strip_name
func x5_strip_name(owner C.uintptr_t, data *C.x5_wide, length *C.size_t) C.int {
	h := cgo.Handle(owner).Value().(*services)
	if h.tid != platform.ThreadID() || !h.opened || h.closed || length == nil || uint64(*length) > math.MaxInt || (data == nil && *length != 0) {
		h.fail(errors.New("invalid SDK name filter call"))
		return 0
	}

	units := unsafe.Slice(data, int(*length))
	n := 0
	for _, v := range units {
		switch v {
		case '>', '<', '&', ':', '/', '\\':
			continue
		}
		units[n] = v
		n++
	}
	*length = C.size_t(n)
	return 1
}
