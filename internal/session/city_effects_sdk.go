//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "city_effects_sdk.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (h *services) useCityVisibleEffects(p gamecore.Provider, c *cityEntityRuntime, mode uint32) error {
	if err := h.checkCityPreparationSDK(p, c.binding.sdk); err != nil {
		return err
	}
	live := activeClient.Load()
	if live == nil || live.host != h || live.provider != p || !live.hasGraphicsCRT() {

		return &nap.UnsupportedCurrent{Operation: "City visible-effects call lacks the existing bound graphics CRT scope"}
	}
	var rows C.x5_city_effect_rows
	var failure C.x5_failure
	if C.x5_city_effects_at_v1(p.Handle, p.Base, C.uintptr_t(c.binding.sdk), C.uint32_t(mode), C.uintptr_t(live.token), &rows, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	defer C.x5_city_effects_drop(rows.storage)
	if err := Check(p); err != nil {
		return err
	}
	for _, raw := range unsafe.Slice(rows.names, int(rows.count)) {
		if raw == nil {
			return errors.New("City SDK visible effect has no raw name")
		}
		name := C.GoString(raw)
		err := c.effects.UseCurrentEffect(name, presentation.CityCurrentEffectPorts{
			Select: func() (presentation.CityCurrentEffectSource, error) { return h.selectCityCurrentEffect(p, raw) },
			Acquire: func(path string, flags uint32) (*nap.CurrentAsset, error) {
				if h.graphicsAssets == nil {
					return nil, errors.New("City effect has no canonical CurrentAssets")
				}
				return h.graphicsAssets.Acquire(path, flags)
			},
			CurrentGroup: func() (nap.CurrentAVReference, error) { return c.group84.Borrow(), nil },
			UpdateGroup: func() error {
				at := c.binding.unitFields.Time
				group := c.group84.Borrow()
				return group.Update(at, true)
			},
		})
		if err != nil {
			return err
		}
	}

	return c.effects.StopUnseenCurrentEffects()
}

func (h *services) selectCityCurrentEffect(p gamecore.Provider, raw *C.char) (presentation.CityCurrentEffectSource, error) {
	var id C.int32_t
	var failure C.x5_failure
	if C.x5_city_effect_type_v1(p.Handle, p.Base, raw, &id, &failure) == 0 {
		return presentation.CityCurrentEffectSource{}, errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return presentation.CityCurrentEffectSource{}, err
	}
	if id == -1 {
		return presentation.CityCurrentEffectSource{}, &nap.UnsupportedCurrent{Operation: "city has no handler for invalid effect definitions"}
	}
	var info C.uintptr_t
	var rawPath *C.char
	if C.x5_city_effect_path_v1(p.Handle, p.Base, id, &info, &rawPath, &failure) == 0 {
		return presentation.CityCurrentEffectSource{}, errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return presentation.CityCurrentEffectSource{}, err
	}
	if rawPath == nil {
		return presentation.CityCurrentEffectSource{}, errors.New("City EffectInfo path is NULL")
	}
	path, err := h.codePage.Decode([]byte(C.GoString(rawPath)))
	if err != nil {
		return presentation.CityCurrentEffectSource{}, err
	}
	return presentation.CityCurrentEffectSource{
		Path: path,
		Scale: func() (float32, error) {
			var value C.float
			var failure C.x5_failure
			if C.x5_city_effect_scale_v1(p.Handle, p.Base, info, &value, &failure) == 0 {
				return 0, errors.New(C.GoString(&failure.text[0]))
			}
			return float32(value), Check(p)
		},
	}, nil
}
