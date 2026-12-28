//go:build bts319 && linux && amd64 && cgo

package script

/*
#include <stdlib.h>
#include "bridge.h"
*/
import "C"
import (
	"errors"
	"math"
	"unsafe"
)

func (r *Runtime) pythonState(load bool, payload []byte) ([]byte, error) {
	if err := r.ready(); err != nil {
		return nil, err
	}
	if r.resolver == 0 {
		return nil, errors.New("save callback requires mounted Python modules")
	}
	var data unsafe.Pointer
	var n C.size_t
	var loading C.int
	if load {
		loading = 1
	}
	var failure C.x5_python_failure
	err := r.uiCall(func() error {
		if C.x5_python_state_v1(r.handle, loading, unsafe.Pointer(unsafe.SliceData(payload)), C.size_t(len(payload)), &data, &n, &failure) == 0 {
			return errors.New(C.GoString(&failure.message[0]))
		}
		return nil
	})
	defer C.free(data)
	if err != nil {
		return nil, err
	}
	if uint64(n) > math.MaxInt {
		return nil, errors.New("Python save payload exceeds address space")
	}
	return append([]byte(nil), unsafe.Slice((*byte)(data), int(n))...), nil
}

func (r *Runtime) SavePythonState() ([]byte, error) { return r.pythonState(false, nil) }

func (r *Runtime) LoadPythonState(data []byte) error { _, err := r.pythonState(true, data); return err }
