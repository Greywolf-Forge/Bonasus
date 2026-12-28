//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "setup_random.h"
*/
import "C"
import (
	"errors"
	"fmt"
	"slices"

	"bonasusx5/internal/gamecore"
)

func PrepareMapOptions(p gamecore.Provider, m *MapSettings, selected []int32, call func(int, string) (PythonResult, error)) error {
	h, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	if m == nil || h.mapScript == nil || m.Module != h.mapScript.name || !h.gameConfigured || h.worldSetupRandom == nil || h.gameStarted || call == nil {
		return errors.New("map options require the active new-game generator")
	}
	values := slices.Clone(m.Defaults)
	if selected != nil {
		if len(selected) != len(values) {
			return fmt.Errorf("selected %d map options, native generator has %d", len(selected), len(values))
		}
		for i, v := range selected {
			if v == m.Defaults[i] {
				continue
			}
			if v < -1 {
				return fmt.Errorf("map option %d has invalid selection %d", i, v)
			}
			if v == -1 {
				random, e := call(i, "isRandomCustomMapOption")
				if e != nil {
					return e
				}
				if random.Called && random.Value == 0 {
					return fmt.Errorf("map option %d suppresses Random", i)
				}
			} else {
				n, e := call(i, "getNumCustomMapOptionValues")
				if e != nil {
					return e
				}
				if !n.Written || v >= n.Value {
					return fmt.Errorf("map option %d value %d outside current inventory %d", i, v, n.Value)
				}
			}
		}
		copy(values, selected)
	}
	for i, v := range values {
		if v < -1 {
			return fmt.Errorf("option %d invalid native value %d", i, v)
		}
		if v != m.Defaults[i] {
			if e := writeMapOption(p, i, v); e != nil {
				return e
			}
		}
	}
	rng := h.worldSetupRandom
	for i, v := range values {
		if v != -1 {
			continue
		}
		n, e := call(i, "getNumCustomMapOptionValues")
		if hostErr := Check(p); hostErr != nil {
			return hostErr
		}
		if e != nil && !n.Raised {
			return e
		}
		chosen := int32(0)
		if n.Called && e == nil {

			drawn, e := rng.draws(1, uint16(n.Value), fmt.Sprintf("Choosing custom map option #%d at random", i))
			if e != nil {
				return e
			}
			chosen = int32(drawn[0])
		}
		if e = writeMapOption(p, i, chosen); e != nil {
			return e
		}
		values[i] = chosen
	}
	m.Values = values
	return nil
}

func writeMapOption(p gamecore.Provider, i int, v int32) error {
	var failure C.x5_failure
	if C.x5_map_option_v1(p.Handle, p.Base, C.int32_t(i), C.int32_t(v), &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return Check(p)
}
