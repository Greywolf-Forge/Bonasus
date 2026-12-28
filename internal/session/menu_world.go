//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "menu_world.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
)

func PreviewMenuSetup(p gamecore.Provider, t *gametext.Catalog) (MenuSetup, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return MenuSetup{}, err
	}

	if !h.coresPrepared {
		if err = PrepareInitCores(p); err != nil {
			return MenuSetup{}, err
		}
	}
	prefs := h.catalog.StartPreferences()
	var failure C.x5_failure
	for _, axis := range []struct {
		family C.int32_t
		name   string
	}{{C.X5_WORLD, prefs.World}, {C.X5_CLIMATE, prefs.Climate}, {C.X5_SEA, prefs.SeaLevel}} {
		b := []byte(axis.name)
		if C.x5_menu_ini_axis_v1(p.Handle, p.Base, axis.family, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(b))), C.size_t(len(b)), &failure) == 0 {
			return MenuSetup{}, errors.New(C.GoString(&failure.text[0]))
		}
	}
	for _, loaded := range []C.int{1, 0} {
		if C.x5_menu_copy_ini_game_v1(p.Handle, p.Base, loaded, &failure) == 0 {
			return MenuSetup{}, errors.New(C.GoString(&failure.text[0]))
		}
	}
	var world, climate, sea C.int32_t
	if C.x5_menu_world_values_v1(p.Handle, p.Base, &world, &climate, &sea, &failure) == 0 {
		return MenuSetup{}, errors.New(C.GoString(&failure.text[0]))
	}
	if err = Check(p); err != nil {
		return MenuSetup{}, err
	}
	return menuSetupChoices(p, t, map[C.int32_t]int32{C.X5_WORLD: int32(world), C.X5_CLIMATE: int32(climate), C.X5_SEA: int32(sea)})
}

func CancelStaging(p gamecore.Provider) error {
	h, err := preMenuOwner(p)
	if err != nil {
		return err
	}
	if !h.unitFrame.menuActive || h.gameConfigured || h.mapScript != nil {
		return errors.New("staging cancellation requires the main menu between map selections")
	}
	var failure C.x5_failure
	if C.x5_menu_restore_ini_map_v1(p.Handle, p.Base, &failure) == 0 {
		return errors.Join(errors.New(C.GoString(&failure.text[0])), Check(p))
	}
	return Check(p)
}
