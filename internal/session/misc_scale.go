//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include <stdlib.h>
#include "misc_scale.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

func (h *services) miscArtScale(p gamecore.Provider, tag string) (float32, error) {
	owner, err := postMenuOwner(p)
	if err != nil {
		return 0, err
	}
	if owner != h {
		return 0, errors.New("MiscArt scale outside its SDK owner")
	}
	name := C.CString(tag)
	defer C.free(unsafe.Pointer(name))
	var value C.float
	var failure C.x5_failure
	if C.x5_misc_scale_v1(p.Handle, p.Base, name, &value, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}

	return float32(value), Check(p)
}
