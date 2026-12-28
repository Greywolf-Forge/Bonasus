//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "camera.h"
#include "city_effects_sdk.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (body *CityBody) cameraOrigin() ([3]float32, error) {
	return body.Origin, nil
}

func (b *entityBinding) cityCameraModel(owner, id int) (cityCameraModel, error) {
	if b == nil || b.Removed || b.Kind != CityEntity {
		return nil, errors.New("city camera refers to an expired entity")
	}
	if c := b.cityCurrent; c != nil {
		if c.binding != b || c.retired || c.terminalEntered {
			return nil, &nap.UnsupportedCurrent{Operation: "city entity has no live allocation"}
		}
		if c.failure != nil {
			return nil, c.failure
		}
		return &c.model, nil
	}
	body := b.CityBody
	if body == nil || body.Serial != b.Serial || body.Owner != owner || body.ID != id {
		return nil, &nap.UnsupportedCurrent{Operation: "city entity has no live body"}
	}
	return body, nil
}

func (b *entityBinding) cityCameraBuilding(building int32) ([3]float32, bool, error) {
	if c := b.cityCurrent; c != nil {
		return c.cameraBuildingPoint(building)
	}
	point, found := b.cityBuildingPoints[building]
	return point, found, nil
}

func FocusCityBuilding(p gamecore.Provider, id, building int32) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	check := func() error {
		live, err := postMenuOwner(p)
		if err != nil {
			return err
		}
		if live != h {
			return errors.New("city camera lost its SDK interface")
		}
		return nil
	}
	var city *entityBinding
	return focusCityCamera(building, cityCameraCalls{
		Model: func() (cityCameraModel, error) {
			var source C.x5_city_focus
			var failure C.x5_failure
			if C.x5_city_focus_v1(p.Handle, p.Base, C.int(id), &source, &failure) == 0 {
				return nil, errors.New(C.GoString(&failure.text[0]))
			}
			if err := check(); err != nil {
				return nil, err
			}
			if source.entity == nil {
				return nil, nil
			}
			city = h.entities.byHolder[source.entity]
			if city == nil || city.sdk == 0 || h.entities.bySDK[city.sdk] != source.entity {
				return nil, errors.New("city camera refers to an expired entity")
			}
			return city.cityCameraModel(int(source.owner), int(source.id))
		},
		Building: func(building int32) ([3]float32, bool, error) {
			if err := check(); err != nil {
				return [3]float32{}, false, err
			}
			return city.cityCameraBuilding(building)
		},
		Look: func(point [3]float32) error {
			if err := check(); err != nil {
				return err
			}
			if h.transport.combatFocus {
				h.setCombatFocus(false)
				if err := check(); err != nil {
					return err
				}
			}
			if h.cityScreen {
				if err := (citySelection{p: p, host: h}).clear(); err != nil {
					return err
				}
				if err := check(); err != nil {
					return err
				}
			}
			control := h.mainCamera
			if control == nil {
				return &nap.UnsupportedCurrent{Operation: "city view has no active camera"}
			}
			point, err := h.nearestCameraImage(point)
			if err != nil {
				return err
			}
			if err := check(); err != nil {
				return err
			}
			if h.mainCamera != control {
				return errors.New("nearest image query replaced the city camera")
			}

			return h.selectMainCameraTarget(p, point, presentation.CameraLookShrine, nil)
		},
		EffectID: func() (int, error) {
			if err := check(); err != nil {
				return 0, err
			}
			key := C.CString("EFFECT_CREATION_BIG_FAST")
			defer C.free(unsafe.Pointer(key))
			var id C.int32_t
			var failure C.x5_failure

			if C.x5_city_effect_type_v1(p.Handle, p.Base, key, &id, &failure) == 0 {
				return 0, errors.New(C.GoString(&failure.text[0]))
			}
			return int(id), check()
		},
		Effect: func(id int, point [3]float32) error {
			if err := check(); err != nil {
				return err
			}
			disabled, err := ClientOption(p, true, 6)
			if err != nil || disabled {
				return err
			}
			calls := h.ordinaryEffectCalls(p)

			calls.resolve = func(id int) (TriggeredEffect, error) {
				if err := check(); err != nil {
					return TriggeredEffect{}, err
				}
				return h.readOrdinaryEffectDefinition(p, id)
			}
			_, err = h.ordinaryEffects.construct(TriggeredEffect{ID: id, Point: point}, calls)
			return err
		},
	})
}
