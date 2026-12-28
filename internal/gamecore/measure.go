//go:build linux && amd64 && cgo && bts319 && x5measure

package gamecore

/*
#cgo CXXFLAGS: -DX5_MEASURE_BOUNDARY
#include "abi.h"
int x5_v1_random_seeds(x5_core *, uint32_t *, size_t, char *, size_t);
*/
import "C"

import (
	"bytes"
	"errors"
	"runtime/cgo"
	"unsafe"
)

func withMeasuredReads(path string, use func(func([]uint32) error) error) error {
	_, err := WithProvider(path, func(provider Provider) error {
		core := (*C.x5_core)(provider.core)
		var diag [512]C.char
		if C.x5_v1_random_create(core, &diag[0], C.size_t(len(diag))) != 0 {
			return errors.New(C.GoString(&diag[0]))
		}
		streams := &streams{input: bytes.NewReader([]byte{0x89, 0x67, 0x45, 0x23})}
		handle := cgo.NewHandle(streams)
		defer handle.Delete()
		var fp C.x5_fpu
		if C.x5_v1_random_read(core, C.uintptr_t(handle), &fp, &diag[0], C.size_t(len(diag))) != 0 {
			return errors.Join(errors.New(C.GoString(&diag[0])), streams.err)
		}
		return use(func(out []uint32) error {
			if len(out) == 0 {
				return nil
			}
			p := (*C.uint32_t)(unsafe.Pointer(&out[0]))
			var status C.int
			if len(out) == 1 {
				status = C.x5_v1_random_seed(core, p, &diag[0], C.size_t(len(diag)))
			} else {
				status = C.x5_v1_random_seeds(core, p, C.size_t(len(out)), &diag[0], C.size_t(len(diag)))
			}
			if status != 0 {
				return errors.New(C.GoString(&diag[0]))
			}
			return nil
		})
	})
	return err
}
