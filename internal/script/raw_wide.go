//go:build bts319 && linux && amd64 && cgo

package script

/*
#include "bridge.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

func (r *Runtime) rawWideArgs(words []uint16) (unsafe.Pointer, func(), error) {
	if err := r.ready(); err != nil {
		return nil, nil, err
	}
	var args unsafe.Pointer
	var failure C.x5_python_failure
	if C.x5_python_raw_wide_args_v1(r.handle, (*C.uint16_t)(unsafe.Pointer(unsafe.SliceData(words))), C.size_t(len(words)), &args, &failure) == 0 {

		if args != nil {
			C.x5_map_release_args_v1(args)
		}
		return nil, nil, errors.New(C.GoString(&failure.message[0]))
	}
	return args, func() { C.x5_map_release_args_v1(args) }, nil
}
