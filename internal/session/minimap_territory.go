//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "minimap.h"
#include "portrait.h"
*/
import "C"
import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/minimap"
)

func UpdateMinimapTerritory(p gamecore.Provider, s *minimap.Surface, mode int, alpha float32) error {
	if _, err := postMenuOwner(p); err != nil {
		return err
	}
	grid := s.Grid()
	owners := make([]C.int32_t, grid.X*grid.Y)
	var f C.x5_failure
	if C.x5_minimap_revealed_owners(p.Handle, p.Base, unsafe.SliceData(owners), C.size_t(len(owners)), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	colors := make(map[C.int32_t][4]float32)
	for i, owner := range owners {
		if owner == -1 {
			continue
		}
		color, exists := colors[owner]
		if !exists {
			var err error
			color, err = primaryPlayerColor(p, int32(owner))
			if err != nil {
				return err
			}
			colors[owner] = color
		}
		if err := s.SetColor(mode, i%grid.X, i/grid.X, color, alpha); err != nil {
			return err
		}
	}
	return Check(p)
}

func primaryPlayerColor(p gamecore.Provider, owner int32) ([4]float32, error) {
	var id C.int32_t
	var f C.x5_failure
	if C.x5_portrait_primary_v1(p.Handle, p.Base, 0, C.int(owner), &id, &f) == 0 {
		return [4]float32{}, errors.New(C.GoString(&f.text[0]))
	}
	return InfoColor(p, int32(id))
}

func MinimapClearColor(p gamecore.Provider) ([4]float32, error) {
	if _, err := postMenuOwner(p); err != nil {
		return [4]float32{}, err
	}
	var f C.x5_failure
	var id C.int32_t
	if C.x5_minimap_clear_color(p.Handle, p.Base, &id, &f) == 0 {
		return [4]float32{}, errors.New(C.GoString(&f.text[0]))
	}
	return InfoColor(p, int32(id))
}
