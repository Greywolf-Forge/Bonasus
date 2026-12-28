//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"encoding/json"
	"fmt"
	"os"
)

var traceMapPointCamera = os.Getenv("X5_TRACE_MAP_POINT") != ""

type cameraSourceTrace struct {
	Incarnation  uint32
	SourceSerial uint64
}

func traceCameraSource(v *CameraTarget) {
	value := cameraSourceTrace{Incarnation: v.Incarnation, SourceSerial: v.SourceSerial}
	if line, err := json.Marshal(value); err == nil {
		fmt.Fprintf(os.Stderr, "X5_CAMERA_SOURCE %s\n", line)
	}
}
