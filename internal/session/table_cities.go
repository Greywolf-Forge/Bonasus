//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "city_selection.h"
*/
import "C"

import (
	"strings"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

func SyncTableCities(p gamecore.Provider, names []string) error {
	if err := Check(p); err != nil {
		return err
	}
	s := citySelection{p, activeClient.Load().host}

	if err := s.clear(); err != nil || len(names) == 0 {
		return err
	}
	var storage unsafe.Pointer
	var items *C.x5_named_city
	var count C.size_t
	var failure C.x5_failure
	rc := C.x5_numeric_city_slots_v1(p.Handle, p.Base, &storage, &items, &count, &failure)
	if err := nativePointerResult(p, rc, &failure); err != nil {
		return err
	}
	defer C.x5_numeric_city_slots_drop(storage)
	slots := unsafe.Slice(items, int(count))
	slotNames := make([]string, len(slots))
	for i, slot := range slots {
		var err error
		slotNames[i], err = wideText(slot.name, slot.size)
		if err != nil {
			return err
		}
	}
	for _, text := range names {
		for i, name := range slotNames {
			if strings.HasPrefix(text, name) {
				if err := s.change(C.X5_CITY_APPEND, slots[i].city.ptr, false); err != nil {
					return err
				}
				break
			}
		}
	}
	return nil
}
