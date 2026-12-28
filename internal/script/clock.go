//go:build bts319 && linux && amd64 && cgo

package script

import "C"

import (
	"sync"
	"time"
)

var assetClockOrigin = sync.OnceValue(time.Now)

//export x5_go_windows_clock
func x5_go_windows_clock() C.double {
	return C.double(time.Since(assetClockOrigin()).Seconds())
}
