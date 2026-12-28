//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package script

/*
#include "bridge.h"
*/
import "C"

import (
	"runtime/cgo"

	"bonasusx5/internal/session"
)

type cameraZoomBorrow struct {
	r       *Runtime
	setZoom func(float32) error
}

//export x5_script_borrow_camera_zoom
func x5_script_borrow_camera_zoom(token C.uintptr_t, out *C.uintptr_t, detail **C.char) C.int {
	r := cgo.Handle(token).Value().(*Runtime)
	if err := r.ready(); err != nil {
		*detail = C.CString(err.Error())
		return 0
	}
	setZoom, err := session.BorrowCameraZoom(r.provider)
	if err != nil {
		*detail = C.CString(err.Error())
		return 0
	}
	*out = C.uintptr_t(cgo.NewHandle(&cameraZoomBorrow{r: r, setZoom: setZoom}))
	return 1
}

//export x5_script_camera_zoom
func x5_script_camera_zoom(receiver C.uintptr_t, value C.float, detail **C.char) C.int {
	borrow := cgo.Handle(receiver).Value().(*cameraZoomBorrow)
	if err := borrow.r.ready(); err != nil {
		*detail = C.CString(err.Error())
		return 0
	}
	if err := borrow.setZoom(float32(value)); err != nil {
		*detail = C.CString(err.Error())
		return 0
	}
	return 1
}

//export x5_script_release_camera_zoom
func x5_script_release_camera_zoom(receiver C.uintptr_t) {
	cgo.Handle(receiver).Delete()
}
