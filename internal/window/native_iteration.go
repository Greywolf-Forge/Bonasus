//go:build libgodot && linux && amd64 && cgo

package window

import "time"

type NativeIterationObservation struct {
	Reached, NativeOK, NativeStop bool
	Enter, Leave                  time.Time
}
