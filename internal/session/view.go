//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "view.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

var ErrNoPerspective = errors.New("no active player perspective")

func ActivePerspective(p gamecore.Provider) (int, int, error) {
	if _, err := postMenuOwner(p); err != nil {
		return 0, 0, err
	}
	info, err := readPerspective(p)
	return int(info.player), int(info.team), err
}

func readPerspective(p gamecore.Provider) (info C.x5_perspective, err error) {
	var failure C.x5_failure
	if C.x5_view_v1(p.Handle, p.Base, &info, nil, 0, &failure) == 0 {
		return info, errors.New(C.GoString(&failure.text[0]))
	}
	if err = Check(p); err == nil && info.player < 0 {
		err = ErrNoPerspective
	}
	return
}

func CaptureVisibility(p gamecore.Provider) (*presentation.Visibility, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if !h.mapAllocated && (h.cold == nil || h.cold.mapBytes == 0) {
		return nil, errors.New("visibility requires allocated SDK plots")
	}
	info, err := readPerspective(p)
	if err != nil {
		return nil, err
	}
	var failure C.x5_failure
	w, ht, err := mapDimensions(int32(info.width), int32(info.height), 1, 1)
	if err != nil {
		return nil, err
	}
	states := make([]byte, int(w)*int(ht))
	if C.x5_view_v1(p.Handle, p.Base, &info, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(states))), C.size_t(len(states)), &failure) == 0 {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	if err = Check(p); err != nil {
		return nil, err
	}

	rememberedLight := float64(info.remembered_light)
	if h.bareMapMode() {
		rememberedLight = 1
	}
	vis, err := presentation.NewVisibility(int(w), int(ht), int(info.player), int(info.team), info.wrap_x != 0, info.wrap_y != 0, rememberedLight, states)
	if err != nil {
		return nil, err
	}
	return vis.WithFogMode(h.plots.fogMode), nil
}
