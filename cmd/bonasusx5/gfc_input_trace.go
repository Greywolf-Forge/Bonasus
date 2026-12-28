//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"bonasusx5/internal/gfc"
)

var gfcInputTraceEnabled = os.Getenv("X5_TRACE_GFC_INPUT") == "1"

func observeGFCInput(boundary string, in gfc.Input, fields map[string]any) {
	if !gfcInputTraceEnabled {
		return
	}
	owner, activation, allocation := in.HoverIdentity()
	fields["Owner"], fields["Boundary"], fields["TimeUnixNano"] = "SDK.Go", boundary, time.Now().UnixNano()
	fields["Dialog"], fields["Control"], fields["Screen"] = in.Dialog, in.Control, in.IsScreen()
	fields["IdentityOwner"], fields["Activation"], fields["Allocation"] = owner, activation, allocation
	fields["FramePresent"] = in.Frame != nil
	if in.Frame != nil {
		fields["Revision"] = in.Frame.Revision()
	}
	b, err := json.Marshal(fields)
	if err != nil {
		fmt.Fprintf(os.Stderr, "X5_GFC_INPUT encoding error: %v\n", err)
		return
	}
	fmt.Fprintf(os.Stderr, "X5_GFC_INPUT %s\n", b)
}
