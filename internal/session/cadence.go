//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "cadence.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"errors"
)

func GameMilliseconds() uint32 { return uint32(C.x5_game_milliseconds()) }
func CanAdvance(p gamecore.Provider) (bool, error) {
	if err := Check(p); err != nil {
		return false, err
	}
	var v C.int
	var e C.x5_failure
	if C.x5_can_advance(p.Handle, p.Base, &v, &e) == 0 {
		return false, errors.New(C.GoString(&e.text[0]))
	}
	return v != 0, Check(p)
}
