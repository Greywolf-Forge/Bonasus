//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "autoplay.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"errors"
	"fmt"
	"math"
)

func AutoPlay(p gamecore.Provider, seat, turns int) (int, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return 0, err
	}
	if !h.coldUpdateReady() || seat < 0 || seat > math.MaxInt32 || turns < 0 || turns > math.MaxInt32 {
		return 0, errors.New("invalid autoplay request outside a running single-player game")
	}
	var remaining C.int32_t
	var f C.x5_failure
	if C.x5_autoplay_v1(p.Handle, p.Base, C.int32_t(seat), C.int32_t(turns), &remaining, &f) == 0 {
		return 0, errors.New(C.GoString(&f.text[0]))
	}
	if err = Check(p); err != nil {
		return 0, err
	}
	if remaining < 0 || turns > 0 && int(remaining) != turns {
		return 0, fmt.Errorf("SDK autoplay counter %d after request for %d", remaining, turns)
	}
	return int(remaining), nil
}
