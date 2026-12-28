//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "attachable.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

type attachablePath struct {
	Type, Path string
	ID         int
	Valid      bool
}

func (h *services) readAttachablePath(p gamecore.Provider, name string) (attachablePath, error) {
	encoded, err := h.codePage.Encode(name)
	if err != nil {
		return attachablePath{}, err
	}
	key := C.CString(encoded)
	defer C.free(unsafe.Pointer(key))
	var info C.x5_attachable_path
	var failure C.x5_failure
	if C.x5_named_attachable_path(p.Handle, p.Base, key, &info, &failure) == 0 {
		return attachablePath{}, errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return attachablePath{}, err
	}
	out := attachablePath{ID: -1}
	if info.valid == 0 {
		return out, nil
	}
	out.ID, out.Valid = int(info.id), true
	if out.Type, err = h.codePage.Decode([]byte(C.GoString(info._type))); err != nil {
		return out, err
	}
	out.Path, err = h.codePage.Decode([]byte(C.GoString(info.path)))
	return out, err
}
func (h *services) readAttachableScale(p gamecore.Provider, id int) (float32, bool, error) {
	var value C.float
	var valid C.int
	var failure C.x5_failure
	if C.x5_attachable_scale(p.Handle, p.Base, C.int(id), &value, &valid, &failure) == 0 {
		return 0, false, errors.New(C.GoString(&failure.text[0]))
	}
	return float32(value), valid != 0, Check(p)
}
