//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "sign_display_queries.h"
*/
import "C"

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
)

func (q signGraphQueries) activePlayer() (int32, error) {
	if err := q.check(); err != nil {
		return 0, err
	}
	var out C.int32_t
	var failure C.x5_failure
	if C.x5_sign_active_player_v1(q.provider.Handle, q.provider.Base, &out, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return int32(out), q.check()
}
func (q signGraphQueries) playerTeam(player int32) (int32, error) {
	if err := q.check(); err != nil {
		return 0, err
	}
	var out C.int32_t
	var failure C.x5_failure
	if C.x5_sign_player_team_v1(q.provider.Handle, q.provider.Base, C.int32_t(player), &out, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return int32(out), q.check()
}

func (q signGraphQueries) visibilityCalls() signVisibilityCalls {
	return signVisibilityCalls{
		mask: func() (presentation.RenderMask, error) {
			if err := q.check(); err != nil {
				return 0, err
			}
			if !q.host.render.live {
				return 0, errors.New("Sign visibility outlived its renderer")
			}
			return q.host.render.mask, nil
		},
		capture: func() (bool, error) {
			if err := q.check(); err != nil {
				return false, err
			}
			globe, err := q.host.currentGlobeRenderer()
			if err != nil {
				return false, err
			}
			return globe.CaptureActive()
		},
		activePlayer: q.activePlayer,
		team:         q.playerTeam,
	}
}

func (q signGraphQueries) cameraCalls(cameras []presentation.WorldFrame, fallback func() *lsystem.DefinitionTransform, draw func(presentation.WorldFrame) error) signCameraCalls {
	return signCameraCalls{
		fallback: fallback,
		mode: func() (uint32, error) {
			if err := q.check(); err != nil {
				return 0, err
			}
			return q.host.currentDetailMode()
		},
		point: q.point,
		normal: func(point [3]float32) ([3]float32, error) {
			if err := q.check(); err != nil {
				return [3]float32{}, err
			}
			globe, err := q.host.currentGlobeRenderer()
			if err != nil {
				return [3]float32{}, err
			}
			return globe.NormalAt(point)
		},
		at: func(name string, at float32) (float64, error) {
			if err := q.check(); err != nil {
				return 0, err
			}
			return q.host.currentDetailAt(q.provider, name, at)
		},
		divisor: func(point [3]float32) (float64, error) {
			if err := q.check(); err != nil {
				return 0, err
			}
			if cameras == nil {
				return 0, &nap.UnsupportedCurrent{Operation: "map sign: camera range is unavailable"}
			}
			if !q.host.unitFrame.initialized || q.host.unitFrame.activeFrame == nil {
				return 0, errors.New("map sign: queued view width was lost")
			}
			return presentation.HealthBillboardDivisor(point, cameras, q.host.unitFrame.activeFrame.Camera.Width)
		},
		draw: draw,
	}
}
