//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "city_info.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

func interfaceArtPath(p gamecore.Provider, h *services, tag string) (string, error) {
	key := C.CString(tag)
	defer C.free(unsafe.Pointer(key))
	var name *C.char
	var f C.x5_failure
	if C.x5_interface_art_path(p.Handle, p.Base, key, &name, &f) == 0 {
		return "", errors.New(C.GoString(&f.text[0]))
	}
	if e := Check(p); e != nil {
		return "", e
	}
	file, e := h.codePage.Decode([]byte(C.GoString(name)))
	if e != nil {
		return "", e
	}
	if file == "" {
		return "", errors.New("empty InterfaceArt path for " + tag)
	}
	return file, nil
}
