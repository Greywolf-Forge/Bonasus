//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "sign_graph_queries.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"errors"
)

type signGraphQueries struct {
	host     *services
	provider gamecore.Provider
	world    MapSignRef
	plot     uintptr
	owner    int32
}

func (q signGraphQueries) check() error {
	if err := Check(q.provider); err != nil {
		return err
	}
	if q.host == nil || activeClient.Load().host != q.host || q.host.shuttingDown {
		return errors.New("Sign graph query lost its application owner")
	}
	return q.host.signs.requireWorld(q.world)
}

func (q *signGraphQueries) bindPlot(x, y int32) error {
	if err := q.check(); err != nil {
		return err
	}
	if q.plot != 0 {
		return errors.New("Sign plot pointer already bound")
	}
	var out C.uintptr_t
	var failure C.x5_failure
	if C.x5_sign_plot_ref_v1(q.provider.Handle, q.provider.Base, C.int32_t(x), C.int32_t(y), &out, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	q.plot = uintptr(out)
	return q.check()
}

func (q signGraphQueries) point() ([3]float32, error) {
	if err := q.check(); err != nil {
		return [3]float32{}, err
	}
	var out [3]C.float
	var failure C.x5_failure
	if C.x5_sign_point_v1(q.provider.Handle, q.provider.Base, C.uintptr_t(q.plot), &out[0], &failure) == 0 {
		return [3]float32{}, errors.New(C.GoString(&failure.text[0]))
	}
	return [3]float32{float32(out[0]), float32(out[1]), float32(out[2])}, q.check()
}

func (q signGraphQueries) primaryColor() ([4]float32, error) {
	if err := q.check(); err != nil {
		return [4]float32{}, err
	}
	var out [4]C.float
	var failure C.x5_failure
	if C.x5_sign_primary_v1(q.provider.Handle, q.provider.Base, C.int32_t(q.owner), &out[0], &failure) == 0 {
		return [4]float32{}, errors.New(C.GoString(&failure.text[0]))
	}
	return [4]float32{float32(out[0]), float32(out[1]), float32(out[2]), float32(out[3])}, q.check()
}

func (q signGraphQueries) skipGraphics() (bool, error) {
	if err := q.check(); err != nil {
		return false, err
	}
	var out C.int32_t
	var failure C.x5_failure
	if C.x5_sign_pitboss_v1(q.provider.Handle, q.provider.Base, &out, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	if err := q.check(); err != nil {
		return false, err
	}
	if out == 0 {
		return false, nil
	}
	return false, &nap.UnsupportedCurrent{Operation: "map sign: Pitboss has no message control context"}
}

func (q signGraphQueries) graphCalls() (signGraphCalls, error) {
	if err := q.check(); err != nil {
		return signGraphCalls{}, err
	}
	return signGraphCalls{
		assets: q.host.graphicsAssets, owner: q.owner,
		artPath: func() (string, error) {
			if err := q.check(); err != nil {
				return "", err
			}
			return interfaceArtPath(q.provider, q.host, "INTERFACE_STRATEGY_BAR_MODEL")
		},
		primaryColor: q.primaryColor,
		plotPoint:    q.point,
		globalFog: func(ref nap.CurrentAVReference) error {
			if err := q.check(); err != nil {
				return err
			}
			tree, root, err := ref.Resolve()
			if err != nil {
				return err
			}
			return attachEntityModelFog(tree, root, func() (nap.CurrentEffectReference, error) {
				if err := q.check(); err != nil {
					return nap.CurrentEffectReference{}, err
				}
				fog, err := q.host.currentFogEffect()
				if err != nil {
					return nap.CurrentEffectReference{}, err
				}
				return fog.EffectReference()
			})
		},
	}, nil
}
