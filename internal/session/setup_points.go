//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "setup_points.h"
#include "setup.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"errors"
)

func AdvancedStartDefault(p gamecore.Provider, chosen AdvancedSettings) (int32, error) {
	if _, e := preMenuOwner(p); e != nil {
		return 0, e
	}
	cat, e := readSetupCatalog(p)
	if e != nil {
		return 0, e
	}
	ids := [3]C.int32_t{}
	for i, f := range []struct {
		family int
		name   string
	}{{C.X5_WORLD, chosen.World}, {C.X5_ERA, chosen.Era}, {C.X5_SPEED, chosen.Speed}} {
		ids[i], e = cat[f.family].resolve(f.name, false)
		if e != nil {
			return 0, e
		}
	}
	var result C.int32_t
	var fail C.x5_failure
	if C.x5_preview_points_v1(p.Handle, p.Base, C.int(ids[0]), C.int(ids[1]), C.int(ids[2]), &result, &fail) == 0 {
		return 0, errors.New(C.GoString(&fail.text[0]))
	}
	return int32(result), Check(p)
}
