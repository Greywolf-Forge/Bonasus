//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "engine.h"
*/
import "C"

import (
	"errors"
	"math"

	"bonasusx5/internal/gamecore"
)

type LandscapeHeight interface {
	HeightAt(point [3]float32, clampAboveWater bool) (float32, error)
}

func WithLandscapeHeight(p gamecore.Provider, terrain LandscapeHeight, run func() error) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if terrain == nil || h.landscape != nil || run == nil {
		return errors.New("invalid or already attached landscape height source")
	}
	h.landscape = terrain
	defer func() { h.landscape = nil }()
	return run()
}

//export x5_engine_height
func x5_engine_height(token C.uintptr_t, x, y, z C.float, clamp C.int, out *C.float) C.int {
	h := mapOwner(token)
	if h == nil || out == nil {
		return 0
	}

	if h.landscape == nil {
		*out = 0
		return 1
	}
	height, err := h.landscape.HeightAt([3]float32{float32(x), float32(y), float32(z)}, clamp != 0)
	if err == nil && (math.IsNaN(float64(height)) || math.IsInf(float64(height), 0)) {
		err = errors.New("landscape returned nonfinite height")
	}
	if err != nil {
		h.fail(err)
		return 0
	}
	*out = C.float(height)
	return 1
}
