//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"unsafe"
)

func (w *Window) readCurrentParticleSurface(held *C.x5_unit_mesh_data, vertices, indices int) (unitMeshSurfaceReadback, error) {
	if err := w.check(); err != nil {
		return unitMeshSurfaceReadback{}, err
	}
	if held == nil || vertices <= 0 || vertices > math.MaxInt/36 || indices <= 0 || indices%3 != 0 {
		return unitMeshSurfaceReadback{}, errors.New("invalid native particle readback extent")
	}
	result := unitMeshSurfaceReadback{
		VertexData: make([]byte, vertices*12), AttributeData: make([]byte, vertices*36),
	}
	var layout C.x5_unit_surface_layout
	var failure C.x5_win_error
	if C.x5_unit_mesh_data_surface_readback(w.native, held,
		(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(result.VertexData))), C.size_t(len(result.VertexData)),
		(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(result.AttributeData))), C.size_t(len(result.AttributeData)),
		&layout, &failure) == 0 {
		return unitMeshSurfaceReadback{}, errors.New(C.GoString(&failure.text[0]))
	}
	got := unitMeshSurfaceLayout{
		Format: uint64(layout.format), Vertices: int(layout.vertices), Indices: int(layout.indices),
		Primitive: int(layout.primitive), VertexStride: int(layout.vertex_stride), AttributeStride: int(layout.attribute_stride),
		PositionOffset: int(layout.position_offset), NormalOffset: int(layout.normal_offset),
		UVOffset: int(layout.uv_offset), UV1Offset: int(layout.uv1_offset),
	}
	const arrays = uint64(1<<0 | 1<<4 | 1<<6 | 1<<9 | 1<<12)
	const format = arrays | 6<<13 | 7<<22 | 1<<26 | 1<<35
	if got.Format != format || got.Vertices != vertices || got.Indices != indices || got.Primitive != 3 ||
		got.VertexStride != 12 || got.AttributeStride != 36 || got.PositionOffset != 0 ||
		got.NormalOffset != 8 || got.UVOffset != 0 || got.UV1Offset != -1 {
		return unitMeshSurfaceReadback{}, fmt.Errorf("native particle P/UV/CUSTOM0/CUSTOM3 surface layout differs: %+v", got)
	}
	result.Layout = got
	return result, nil
}
