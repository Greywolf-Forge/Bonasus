//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "world_picker.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/gamecore"
)

type WorldPickerSelection struct {
	Info                         int32
	Model, Climate, Decal, Gloss string
	Scale                        float32
}

func pickerSlots(w WorldSettings, climates, decals, gloss, sizes int32) (c, water, size int32, err error) {
	if min(climates, decals, gloss, sizes) < 1 || min(w.World, w.Climate, w.SeaLevel) < -1 {
		return 0, 0, 0, errors.New("invalid WorldPickerInfo axis or missing random entry")
	}
	slot := func(id, count int32) int32 {
		if id >= count-1 {
			return 0
		}
		return id + 1
	}
	return slot(w.Climate, climates), slot(w.SeaLevel, min(decals, gloss)), slot(w.World, sizes), nil
}

func foldPickerName(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, name)
}

func ReadWorldPicker(p gamecore.Provider, script string, w WorldSettings) (WorldPickerSelection, error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return WorldPickerSelection{}, err
	}
	var failure C.x5_failure
	fail := func() error { return errors.Join(errors.New(C.GoString(&failure.text[0])), Check(p)) }
	var count C.int32_t
	if C.x5_picker_count_v1(p.Handle, p.Base, &count, &failure) == 0 {
		return WorldPickerSelection{}, fail()
	}
	if count <= 0 {
		return WorldPickerSelection{}, errors.New("empty WorldPickerInfo catalog")
	}
	stem, _, _ := strings.Cut(script, ".")
	key := foldPickerName(stem)
	var selected C.x5_picker_info_v1
	var index C.int32_t
	for i := C.int32_t(0); i < count; i++ {
		var row C.x5_picker_info_v1
		if C.x5_picker_row_v1(p.Handle, p.Base, i, &row, &failure) == 0 {
			return WorldPickerSelection{}, fail()
		}
		name, e := h.codePage.Decode([]byte(C.GoString(row._map)))
		if e != nil {
			return WorldPickerSelection{}, e
		}
		if i == 0 {
			selected = row
		}
		if foldPickerName(name) == key {
			index, selected = i, row
			break
		}
	}
	climate, water, size, err := pickerSlots(w, int32(selected.climates), int32(selected.decals), int32(selected.gloss), int32(selected.sizes))
	if err != nil {
		return WorldPickerSelection{}, fmt.Errorf("WorldPickerInfo %d: %w", index, err)
	}
	var data C.x5_picker_assets_v1
	if C.x5_picker_selection_v1(p.Handle, p.Base, index, C.int32_t(climate), C.int32_t(water), C.int32_t(size), &data, &failure) == 0 {
		return WorldPickerSelection{}, fail()
	}
	result := WorldPickerSelection{Info: int32(index), Scale: float32(math.Abs(float64(data.scale)))}
	if math.IsInf(float64(result.Scale), 0) || math.IsNaN(float64(result.Scale)) {
		return WorldPickerSelection{}, fmt.Errorf("WorldPickerInfo %d has nonfinite scale", index)
	}
	for _, field := range []struct {
		source *C.char
		dest   *string
	}{{selected.model, &result.Model}, {data.climate, &result.Climate}, {data.decal, &result.Decal}, {data.gloss, &result.Gloss}} {
		if field.source == nil {
			return WorldPickerSelection{}, fmt.Errorf("WorldPickerInfo %d has a null asset", index)
		}
		*field.dest, err = h.codePage.Decode([]byte(C.GoString(field.source)))
		if err != nil {
			return WorldPickerSelection{}, err
		}
	}
	return result, Check(p)
}
