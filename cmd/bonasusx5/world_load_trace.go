//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

var worldLoadTraceEnabled = os.Getenv("X5_TRACE_WORLD_LOAD") == "1"

func observeWorldLoad(owner, event string, fields map[string]any) {
	if !worldLoadTraceEnabled {
		return
	}
	fields["Owner"], fields["Event"], fields["TimeUnixNano"] = owner, event, time.Now().UnixNano()
	data, err := json.Marshal(fields)
	if err != nil {
		fmt.Fprintf(os.Stderr, "X5_WORLD_LOAD encoding error: %v\n", err)
		return
	}
	fmt.Fprintf(os.Stderr, "X5_WORLD_LOAD %s\n", data)
}
