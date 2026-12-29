//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "number_keys.h"
#include <stdlib.h>
*/
import "C"

import (
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/userprofile"
)

func numberKey(k InterfaceKey) (int, bool) {
	const kb0 = 2
	digit := int(k.InputType) - kb0
	return digit, digit >= 0 && digit < userprofile.BuildQueueSlots && !(digit == 4 && k.Shift && !k.Ctrl)
}

func keypadDirection(code int32) (int32, bool) {
	const keypad1 = 74
	directions := [...]int32{5, 4, 3, 6, -1, 2, 7, 0, 1}
	i := code - keypad1
	if i < 0 || i >= int32(len(directions)) || directions[i] < 0 {
		return 0, false
	}
	return directions[i], true
}

func (h *services) dispatchDirection(p gamecore.Provider, k InterfaceKey, direction int32) error {
	world, err := h.mainCamera.CameraRelativeDirection(direction, h.mainCameraStartupCalls(p),
		func() (int32, error) { return cameraNumDirections(p) })
	if err != nil {
		return err
	}
	var next C.x5_direction_target
	var f C.x5_failure
	rc := C.x5_direction_target_v1(p.Handle, p.Base, C.int32_t(world), truth(k.Shift), &next, &f)
	if err := nativePointerResult(p, rc, &f); err != nil {
		return err
	}
	switch {
	case next.city != nil:
		err = (citySelection{p, h}).selectTarget(next.city, !h.cityScreen)
	case next.unit != 0:
		origin := [3]float32{float32(next.origin[0]), float32(next.origin[1]), float32(next.origin[2])}
		point, e := h.nearestCameraImage(origin)
		if e != nil {
			return e
		}
		if !k.View.ContainsPoint(point) {
			rc = C.x5_number_look_v1(p.Handle, p.Base, &f)
			err = nativePointerResult(p, rc, &f)
		} else if next.destination != 0 {
			_, err = submitSelectionMove(p, int(next.x), int(next.y), k.Alt, k.Shift, k.Ctrl)
		}
	}
	return err
}

func (h *services) dispatchNumberKey(p gamecore.Provider, key *KeyAction, digit int, assign bool) error {
	city, err := (citySelection{p, h}).head()
	if err != nil {
		return err
	}
	if city.ptr != nil && assign {
		return h.recordBuildQueue(p, city.ptr, digit)
	}
	return h.invokeKey(p, key, func() error {
		switch {
		case city.ptr != nil:
			return h.restoreBuildQueue(p, digit)
		case assign:
			var f C.x5_failure
			rc := C.x5_number_assign_v1(p.Handle, p.Base, C.int32_t(digit), &f)
			return nativePointerResult(p, rc, &f)
		default:
			return recallNumberedUnit(p, digit)
		}
	})
}

func recallNumberedUnit(p gamecore.Provider, digit int) error {
	var cursor C.int
	var f C.x5_failure
	for first := C.int(1); ; first = 0 {
		var unit unsafe.Pointer
		var number C.int32_t
		rc := C.x5_number_next_v1(p.Handle, p.Base, first, &cursor, &unit, &number, &f)
		if err := nativePointerResult(p, rc, &f); err != nil || unit == nil {
			return err
		}
		if int(number) != digit {
			continue
		}
		rc = C.x5_number_select_v1(p.Handle, p.Base, unit, &f)
		if err := nativePointerResult(p, rc, &f); err != nil {
			return err
		}
		rc = C.x5_number_look_v1(p.Handle, p.Base, &f)
		return nativePointerResult(p, rc, &f)
	}
}

func (h *services) dispatchCityArrow(p gamecore.Provider, key *KeyAction, forward bool) error {
	return h.invokeKey(p, key, func() error {
		var f C.x5_failure
		rc := C.x5_cycle_cities_v1(p.Handle, p.Base, truth(forward), &f)
		return nativePointerResult(p, rc, &f)
	})
}

//export x5_build_queue_item_v1
func x5_build_queue_item_v1(token C.uintptr_t, data *C.char, n C.size_t) {
	items := cgo.Handle(token).Value().(*[]string)
	*items = append(*items, string(unsafe.Slice((*byte)(unsafe.Pointer(data)), int(n))))
}

func (h *services) recordBuildQueue(p gamecore.Provider, city unsafe.Pointer, digit int) error {
	return h.mapProfile.RecordBuildQueue(digit, func() ([]string, error) {
		var items []string
		handle := cgo.NewHandle(&items)
		defer handle.Delete()
		var f C.x5_failure
		rc := C.x5_build_queue_read_v1(p.Handle, p.Base, city, C.uintptr_t(handle), &f)
		return items, nativePointerResult(p, rc, &f)
	})
}

func (h *services) restoreBuildQueue(p gamecore.Provider, digit int) error {
	items, err := h.mapProfile.BuildQueue(digit)
	if err != nil {
		return err
	}
	var f C.x5_failure
	rc := C.x5_build_queue_clear_v1(p.Handle, p.Base, &f)
	if err := nativePointerResult(p, rc, &f); err != nil {
		return err
	}
	for _, name := range items {

		item := C.CString(name)
		rc = C.x5_build_queue_load_v1(p.Handle, p.Base, item, &f)
		C.free(unsafe.Pointer(item))
		if err := nativePointerResult(p, rc, &f); err != nil {
			return err
		}
	}
	return nil
}
