//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "minimap.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/minimap"
	"errors"
	"image"
	"math"
	"unsafe"
)

func MinimapSection(p gamecore.Provider, grid image.Point, bounds [4]float32, override minimap.Edges, whole, outside bool) (minimap.Section, error) {
	if e := Check(p); e != nil {
		return minimap.Section{}, e
	}
	if grid.X <= 0 || grid.Y <= 0 || grid.X > math.MaxInt/grid.Y {
		return minimap.Section{}, errors.New("invalid minimap map extent")
	}
	var revealed []byte
	if !whole && override.Left == override.Right {
		revealed = make([]byte, grid.X*grid.Y)
	}
	var wx, wy C.int
	var x, y C.float
	var f C.x5_failure
	if C.x5_minimap_geometry(p.Handle, p.Base, &wx, &wy, &x, &y, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(revealed))), C.size_t(len(revealed)), &f) == 0 {
		return minimap.Section{}, errors.New(C.GoString(&f.text[0]))
	}
	if e := Check(p); e != nil {
		return minimap.Section{}, e
	}
	return minimap.ComputeSection(grid, wx != 0, wy != 0, [2]float32{float32(x), float32(y)}, bounds, override, whole, outside, revealed)
}
func MinimapSectionDirty(p gamecore.Provider) (bool, error) {
	if e := Check(p); e != nil {
		return false, e
	}
	return activeClient.Load().host.interfaceBits[17], nil
}
func DirtyMinimapSection(p gamecore.Provider) error {
	if e := Check(p); e != nil {
		return e
	}
	activeClient.Load().host.setDirty(17, true)
	return nil
}
func ConsumeMinimapSectionDirty(p gamecore.Provider) error {
	if e := Check(p); e != nil {
		return e
	}
	activeClient.Load().host.setDirty(17, false)
	return nil
}
func MinimapCenter(p gamecore.Provider) (bool, error) {
	if e := Check(p); e != nil {
		return false, e
	}
	var center C.int
	var f C.x5_failure
	if C.x5_minimap_center(p.Handle, p.Base, &center, &f) == 0 {
		return false, errors.New(C.GoString(&f.text[0]))
	}
	return center != 0, Check(p)
}
