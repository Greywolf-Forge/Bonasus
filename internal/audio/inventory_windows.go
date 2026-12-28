//go:build cgo

// SPDX-License-Identifier: MIT
package audio

/*
#cgo LDFLAGS: -lole32 -luuid
#include "endpoints.h"
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf16"
	"unsafe"
)

func endpointText(p *C.uint16_t, length C.uint32_t) string {
	return string(utf16.Decode(unsafe.Slice((*uint16)(unsafe.Pointer(p)), length)))
}

func DeviceInventory(ctx context.Context, address string) (*Devices, error) {
	if ctx == nil || address != "default" {
		return nil, errors.New("invalid Windows audio inventory request")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var raw *C.x5_endpoints
	if hr := C.x5_audio_endpoints(&raw); hr < 0 {
		return nil, fmt.Errorf("Windows device inventory: HRESULT %#08x", uint32(hr))
	}
	defer C.x5_audio_release_endpoints(raw)
	result := &Devices{Server: "MMDevice"}
	for index, direction := range []struct {
		rows    *[]Device
		primary *string
	}{{&result.Playback, &result.DefaultPlayback}, {&result.Capture, &result.DefaultCapture}} {
		flow := C.int32_t(index)
		count := C.x5_audio_count(raw, flow)
		for i := C.uint32_t(0); i < count; i++ {
			var row C.x5_endpoint
			C.x5_audio_endpoint(raw, flow, i, &row)
			dev := Device{Index: uint32(i), ID: endpointText(row.id, row.id_units), Description: endpointText(row.description, row.description_units)}
			*direction.rows = append(*direction.rows, dev)
			if row.is_default != 0 {
				*direction.primary = dev.ID
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
