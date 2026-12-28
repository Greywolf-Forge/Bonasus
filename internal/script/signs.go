//go:build bts319 && linux && amd64 && cgo

package script

/*
#include "signs.h"
#include <stdlib.h>
*/
import "C"

import (
	_ "embed"
	"errors"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/session"
)

//go:embed signs.py
var mapSigns string

func signNarrowCaption(data []byte) []uint16 {
	out := make([]uint16, 0, len(data))
	for _, b := range data {
		if b == 0 {
			break
		}
		out = append(out, uint16(b))
	}
	return out
}

//export x5_script_sign_send
func x5_script_sign_send(token C.uintptr_t, op C.int, x, y, player C.int32_t, text *C.char, n C.size_t, detail **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	err := r.ready()
	if err == nil {
		switch op {
		case 0:
			caption := signNarrowCaption(unsafe.Slice((*byte)(unsafe.Pointer(text)), int(n)))
			err = session.AddMapSign(r.provider, int32(x), int32(y), int32(player), caption)
		case 3:
			err = session.OpenMapLandmarkPopup(r.provider, int32(x), int32(y))
		case 2:
			caption := signNarrowCaption(unsafe.Slice((*byte)(unsafe.Pointer(text)), int(n)))
			err = session.AddMapLandmark(r.provider, int32(x), int32(y), caption)
		case 1:
			err = session.RemoveMapSign(r.provider, int32(x), int32(y), int32(player))
		default:
			err = errors.New("unsupported Sign producer")
		}
	}
	if err != nil {
		*detail = C.CString(err.Error())
		return 0
	}
	return 1
}

//export x5_script_sign_count
func x5_script_sign_count(token C.uintptr_t, out *C.int32_t, detail **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	err := r.ready()
	if err == nil {
		var n int
		n, err = session.MapSignCount(r.provider)
		*out = C.int32_t(n)
	}
	if err != nil {
		*detail = C.CString(err.Error())
		return 0
	}
	return 1
}

//export x5_script_sign_at
func x5_script_sign_at(token C.uintptr_t, index C.int32_t, out *C.x5_script_sign_ref, detail **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	err := r.ready()
	if err == nil {
		var ref session.MapSignRef
		ref, err = session.MapSignAt(r.provider, int(index))
		*out = C.x5_script_sign_ref{session: C.uintptr_t(ref.Session), generation: C.uint64_t(ref.Generation), serial: C.uint64_t(ref.Serial)}
	}
	if err != nil {
		*detail = C.CString(err.Error())
		return 0
	}
	return 1
}

//export x5_script_sign_read
func x5_script_sign_read(token C.uintptr_t, ref C.x5_script_sign_ref, out *C.x5_script_sign_value, detail **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	err := r.ready()
	if err == nil {
		var value session.MapSignValue
		value, err = session.ReadMapSign(r.provider, session.MapSignRef{Session: uintptr(ref.session), Generation: uint64(ref.generation), Serial: uint64(ref.serial)})
		if err == nil {
			out.x, out.y, out.player = C.int32_t(value.X), C.int32_t(value.Y), C.int32_t(value.Owner)
			out.units = C.size_t(len(value.Caption))
			if len(value.Caption) != 0 {
				out.caption = (*C.uint16_t)(C.malloc(C.size_t(len(value.Caption) * 2)))
				copy(unsafe.Slice((*uint16)(unsafe.Pointer(out.caption)), len(value.Caption)), value.Caption)
			}
		}
	}
	if err != nil {
		*detail = C.CString(err.Error())
		return 0
	}
	return 1
}
