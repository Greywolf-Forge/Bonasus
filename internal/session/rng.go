//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "rng.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"errors"
)

type RandomState struct{ MapSeed, SyncSeed uint32 }

func ReadRandomState(p gamecore.Provider) (RandomState, error) {
	if _, err := postMenuOwner(p); err != nil {
		return RandomState{}, err
	}
	var a, b C.uint32_t
	var f C.x5_failure
	if C.x5_read_rng_v1(p.Handle, p.Base, &a, &b, &f) == 0 {
		return RandomState{}, errors.New(C.GoString(&f.text[0]))
	}
	return RandomState{uint32(a), uint32(b)}, Check(p)
}
