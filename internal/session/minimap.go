//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "minimap.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"errors"
	"image"
)

func MinimapExtents(p gamecore.Provider) (image.Point, image.Point, error) {
	var w, h, rw, rh C.int
	var f C.x5_failure
	if e := Check(p); e != nil {
		return image.Point{}, image.Point{}, e
	}
	if C.x5_minimap_extents_v1(p.Handle, p.Base, &w, &h, &rw, &rh, &f) == 0 {
		return image.Point{}, image.Point{}, errors.New(C.GoString(&f.text[0]))
	}
	return image.Pt(int(w), int(h)), image.Pt(int(rw), int(rh)), Check(p)
}
func UpdateMinimapColors(p gamecore.Provider) error {
	if e := Check(p); e != nil {
		return e
	}
	var f C.x5_failure
	if C.x5_minimap_refresh_v1(p.Handle, p.Base, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return Check(p)
}

//export x5_minimap_color
func x5_minimap_color(token C.uintptr_t, mode, x, y C.int, r, g, b, a, alpha C.float) {
	h := mapOwner(token)
	if h == nil || h.mainMinimapReceiver == nil {
		return
	}
	_, surface := h.mainMinimapReceiver()
	if surface == nil {
		return
	}
	if err := surface.SetColor(int(mode), int(x), int(y), [4]float32{float32(r), float32(g), float32(b), float32(a)}, float32(alpha)); err != nil {
		h.fail(err)
	}
}
