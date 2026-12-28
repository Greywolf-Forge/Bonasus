//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "formation.h"
*/
import "C"
import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

func drawFigureFloats(p gamecore.Provider, values []float32) error {
	var f C.x5_failure
	if C.x5_layout_draw_v1(p.Handle, p.Base, (*C.float)(unsafe.Pointer(unsafe.SliceData(values))), C.size_t(len(values)), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return nil
}
