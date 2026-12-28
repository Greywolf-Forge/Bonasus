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

type unitMeshSurfaceLayout struct {
	Format                                                                           uint64
	Vertices, Indices, Primitive                                                     int
	VertexStride, AttributeStride, PositionOffset, NormalOffset, UVOffset, UV1Offset int
}

type unitMeshSurfaceReadback struct {
	Layout                    unitMeshSurfaceLayout
	VertexData, AttributeData []byte
}

func (w *Window) readUnitMeshDataSurface(held *C.x5_unit_mesh_data, vertices int) (unitMeshSurfaceReadback, error) {
	return w.readUnitMeshDataSurfaceUV(held, vertices, 1)
}

func (w *Window) readImmutableUnitMeshDataSurface(held *C.x5_unit_mesh_data, vertices, indices int) (unitMeshSurfaceReadback, error) {
	if err := w.check(); err != nil {
		return unitMeshSurfaceReadback{}, err
	}
	if held == nil || vertices <= 0 || vertices > math.MaxInt32 || indices <= 0 || indices > math.MaxInt32 {
		return unitMeshSurfaceReadback{}, errors.New("invalid immutable native mesh readback extent")
	}
	progress, err := w.DrawProgress()
	if err != nil {
		return unitMeshSurfaceReadback{}, err
	}
	if progress.Completed == 0 || progress.Begun != progress.Completed {
		return unitMeshSurfaceReadback{}, errors.New("immutable native mesh readback requires a completed DRAW with none pending")
	}
	result, err := w.readUnitMeshDataSurfaceProfile(held, vertices, 1, true)
	if err != nil {
		return unitMeshSurfaceReadback{}, err
	}
	if result.Layout.Indices != indices {
		return unitMeshSurfaceReadback{}, fmt.Errorf("immutable native mesh index count differs: got %d want %d", result.Layout.Indices, indices)
	}
	return result, nil
}

func (w *Window) readUnitMeshDataSurfaceUV(held *C.x5_unit_mesh_data, vertices, uvCount int) (unitMeshSurfaceReadback, error) {
	return w.readUnitMeshDataSurfaceProfile(held, vertices, uvCount, false)
}

func (w *Window) readUnitMeshDataSurfaceProfile(held *C.x5_unit_mesh_data, vertices, uvCount int, immutable bool) (unitMeshSurfaceReadback, error) {
	if err := w.check(); err != nil {
		return unitMeshSurfaceReadback{}, err
	}
	if uvCount != 1 && uvCount != 2 && !(uvCount == 3 && immutable) {
		return unitMeshSurfaceReadback{}, errors.New("native mesh readback requires its qualified UV profile")
	}
	stride := 12 + 8*uvCount
	if uvCount == 3 {
		stride = 48
	}
	if held == nil || vertices <= 0 || vertices > math.MaxInt/stride {
		return unitMeshSurfaceReadback{}, errors.New("invalid native mesh readback extent")
	}
	result := unitMeshSurfaceReadback{VertexData: make([]byte, vertices*12), AttributeData: make([]byte, vertices*stride)}
	var layout C.x5_unit_surface_layout
	var failure C.x5_win_error
	var ok C.int
	if immutable {
		ok = C.x5_unit_mesh_data_surface_readback_immutable_v1(w.native, held,
			(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(result.VertexData))), C.size_t(len(result.VertexData)),
			(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(result.AttributeData))), C.size_t(len(result.AttributeData)),
			&layout, &failure)
	} else {
		ok = C.x5_unit_mesh_data_surface_readback(w.native, held,
			(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(result.VertexData))), C.size_t(len(result.VertexData)),
			(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(result.AttributeData))), C.size_t(len(result.AttributeData)),
			&layout, &failure)
	}
	if ok == 0 {
		return unitMeshSurfaceReadback{}, errors.New(C.GoString(&failure.text[0]))
	}
	got := unitMeshSurfaceLayout{Format: uint64(layout.format), Vertices: int(layout.vertices), Indices: int(layout.indices),
		Primitive: int(layout.primitive), VertexStride: int(layout.vertex_stride), AttributeStride: int(layout.attribute_stride),
		PositionOffset: int(layout.position_offset), NormalOffset: int(layout.normal_offset), UVOffset: int(layout.uv_offset), UV1Offset: int(layout.uv1_offset)}
	const arrays = uint64(1<<0 | 1<<4 | 1<<6 | 1<<12)

	format := arrays | 6<<13 | 1<<35
	if !immutable {
		format |= 1 << 26
	}
	uv1Offset := -1
	if uvCount >= 2 {
		format |= 1 << 5
		uv1Offset = 8
	}
	normalOffset := 8 * uvCount
	if uvCount == 3 {
		format = uint64(1<<0 | 1<<4 | 1<<5 | 1<<6 | 1<<7 | 1<<12 | 7<<13 | 7<<16 | 1<<35)
		normalOffset = 16
	}
	if got.Vertices != vertices || got.Indices <= 0 || got.Primitive != 3 || got.Format != format ||
		got.VertexStride != 12 || got.AttributeStride != stride || got.PositionOffset != 0 ||
		got.NormalOffset != normalOffset || got.UVOffset != 0 || got.UV1Offset != uv1Offset {
		return unitMeshSurfaceReadback{}, fmt.Errorf("native P/UV/CUSTOM0 float surface layout differs: %+v", got)
	}
	result.Layout = got
	return result, nil
}
