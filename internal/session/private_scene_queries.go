//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "private_scene_queries.h"
#include "portrait.h"
#include "world_flag_appearance.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
)

type privateScenePaletteQueries struct {
	provider                      gamecore.Provider
	host                          *services
	assets                        *nap.CurrentAssets
	player, civilization, palette int32
	selectionStarted, selected    bool
}

func (h *services) privateScenePaletteQueries(p gamecore.Provider) (*privateScenePaletteQueries, error) {
	q := &privateScenePaletteQueries{provider: p, host: h, player: -1, civilization: -1, palette: -1}
	if h != nil {
		q.assets = h.graphicsAssets
	}
	return q, q.check()
}

func (q *privateScenePaletteQueries) check() error {
	if q == nil || q.host == nil || q.assets == nil {
		return errors.New("private palette has no actual application graphics owner")
	}
	h, err := preMenuOwner(q.provider)
	if err != nil {
		return err
	}
	if h != q.host || h.graphicsAssets != q.assets {
		return errors.New("private palette lost its original SDK/graphics owner")
	}
	return nil
}

func (q *privateScenePaletteQueries) scalar(field C.int, id int32) (int32, error) {
	if err := q.check(); err != nil {
		return 0, err
	}
	var value C.int32_t
	var failure C.x5_failure
	if C.x5_private_scene_scalar(q.provider.Handle, q.provider.Base, field, C.int32_t(id), &value, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return int32(value), q.check()
}

func (q *privateScenePaletteQueries) PlayerColor() (int32, error) {
	if err := q.check(); err != nil {
		return 0, err
	}
	if q.selectionStarted {
		return 0, errors.New("private palette selection already has a reached prefix")
	}
	q.selectionStarted = true
	player, err := q.scalar(C.X5_PRIVATE_SCENE_ACTIVE_PLAYER, 0)
	if err != nil {
		return 0, err
	}
	q.player = player
	var palette int32
	if player == -1 {
		count, err := q.scalar(C.X5_PRIVATE_SCENE_CIVILIZATION_COUNT, 0)
		if err != nil {
			return 0, err
		}
		if count <= 0 {
			return 0, errors.New("no civilizations for private palette")
		}
		var choice C.uint16_t
		var failure C.x5_failure
		if C.x5_async_draw_v1(q.provider.Handle, q.provider.Base, C.uint16_t(count), &choice, &failure) == 0 {
			return 0, errors.New(C.GoString(&failure.text[0]))
		}
		q.civilization = int32(choice)
		if err := q.check(); err != nil {
			return 0, err
		}
		palette, err = q.scalar(C.X5_PRIVATE_SCENE_CIVILIZATION_PALETTE, q.civilization)
	} else {
		palette, err = q.paletteScalar(C.X5_FLAG_APPEARANCE_PALETTE, 0)
	}
	if err != nil {
		return 0, err
	}
	q.palette, q.selected = palette, true
	return palette, nil
}

func (q *privateScenePaletteQueries) paletteScalar(field C.int, palette int32) (int32, error) {
	if err := q.check(); err != nil {
		return 0, err
	}
	var value C.int32_t
	var failure C.x5_failure
	if C.x5_flag_appearance_scalar(q.provider.Handle, q.provider.Base, C.int32_t(q.player), field, C.int32_t(palette), &value, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return int32(value), q.check()
}

func (q *privateScenePaletteQueries) PrimaryColor(palette int32) (int32, error) {
	if q == nil || !q.selected || palette != q.palette {
		return 0, errors.New("private primary query lacks its actual PlayerColorTypes")
	}
	return q.paletteScalar(C.X5_FLAG_APPEARANCE_PRIMARY, palette)
}

func (q *privateScenePaletteQueries) SecondaryColor(palette int32) (int32, error) {
	if q == nil || !q.selected || palette != q.palette {
		return 0, errors.New("private secondary query lacks its actual PlayerColorTypes")
	}
	return q.paletteScalar(C.X5_FLAG_APPEARANCE_SECONDARY, palette)
}

func (q *privateScenePaletteQueries) ColorLane(colorType int32, lane int) (float32, error) {
	if err := q.check(); err != nil {
		return 0, err
	}
	if !q.selected {
		return 0, errors.New("private color lane precedes palette selection")
	}
	var value C.float
	var failure C.x5_failure
	if C.x5_flag_appearance_color_lane(q.provider.Handle, q.provider.Base, C.int32_t(colorType), C.int(lane), &value, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return float32(value), q.check()
}

func (q *privateScenePaletteQueries) Decal() (string, error) {
	if err := q.check(); err != nil {
		return "", err
	}
	if !q.selected {
		return "", errors.New("private flag query precedes palette selection")
	}
	var failure C.x5_failure
	if q.player == -1 {
		var value *C.char
		if C.x5_private_scene_civilization_flag(q.provider.Handle, q.provider.Base, C.int32_t(q.civilization), &value, &failure) == 0 {
			return "", errors.New(C.GoString(&failure.text[0]))
		}
		if err := q.check(); err != nil {
			return "", err
		}
		if value == nil {
			return "", errors.New("private civilization flag getter returned a NULL string")
		}
		return q.host.codePage.Decode([]byte(C.GoString(value)))
	}
	var value C.x5_flag_palette
	if C.x5_flag_appearance_decal(q.provider.Handle, q.provider.Base, C.int32_t(q.player), &value, &failure) == 0 {
		return "", errors.New(C.GoString(&failure.text[0]))
	}
	defer C.x5_flag_release(value.storage)
	if err := q.check(); err != nil {
		return "", err
	}
	return wideText(value.decal, value.length)
}
