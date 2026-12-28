//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "globe.h"
*/
import "C"

import (
	"bonasusx5/internal/platform"
	"errors"
	"math"
	"slices"
	"unsafe"
)

type nativeGlobeLayerResult struct {
	tid int
	ptr *C.x5_globe_layer_owner
}

func (r *nativeGlobeLayerResult) retire() error {
	if r == nil || platform.ThreadID() != r.tid {
		return errors.New("SDK Globe result retirement outside its owner thread")
	}
	if r.ptr == nil {
		return errors.New("SDK Globe result already retired")
	}
	C.x5_globe_layer_result_drop_v1(r.ptr)
	r.ptr = nil
	return nil
}

func takeGlobeLayerResult(raw C.x5_globe_layer_result, tid int, reached error) (sdkGlobeLayerData, error) {
	data := sdkGlobeLayerData{indicatorCount: uint64(raw.indicator_count)}
	if raw.owner != nil {
		data.owner = &nativeGlobeLayerResult{tid: tid, ptr: raw.owner}
	}
	if reached != nil {
		return data, reached
	}
	if raw.owner == nil {
		return data, errors.New("SDK Globe result has no typed owner")
	}
	if uint64(raw.color_count) > uint64(math.MaxInt)/16 {
		return data, errors.New("SDK globe colors exceed Go address space")
	}
	if raw.color_count != 0 && raw.colors == nil {
		return data, errors.New("SDK globe colors have a NULL borrow")
	}
	if raw.color_count != 0 {
		data.colours = slices.Clone(unsafe.Slice((*[4]float32)(unsafe.Pointer(raw.colors)), int(raw.color_count)))
	}
	return data, nil
}
