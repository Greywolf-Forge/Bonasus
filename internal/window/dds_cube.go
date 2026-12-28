//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "texture.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"io"
	"math"
	"math/bits"
	"unsafe"

	"bonasusx5/internal/nap"
)

func (w *Window) uploadDDSCube(r io.Reader, size int64) (cachedTexture, error) {
	if err := w.check(); err != nil {
		return cachedTexture{}, err
	}
	cube, err := nap.ReadDDSCube(r, size)
	if err != nil {
		return cachedTexture{}, err
	}
	return w.uploadDecodedDDSCube(cube)
}

func (w *Window) uploadDecodedDDSCube(cube nap.DDSCube) (cachedTexture, error) {
	var err error
	if cube.Size > math.MaxInt32 {
		return cachedTexture{}, errors.New("DDS cube edge exceeds native Image dimensions")
	}
	var mips C.int32_t
	if cube.Levels > 1 {
		if int(cube.Levels) != bits.Len32(cube.Size) {
			return cachedTexture{}, &nap.UnsupportedCurrent{Operation: "native Cubemap requires a complete authored chain or one level"}
		}
		mips = 1
	}
	var format int32
	for i, face := range cube.Faces {
		format, cube.Faces[i], err = w.prepareDDSImage(cube.Size, cube.Size, cube.FourCC, cube.Levels, face)
		if err != nil {
			return cachedTexture{}, fmt.Errorf("cube face %d: %w", i, err)
		}
		if len(cube.Faces[i]) == 0 || len(cube.Faces[i]) != len(cube.Faces[0]) {
			return cachedTexture{}, errors.New("inconsistent native cubemap face extents")
		}
	}
	facePtr := func(i int) *C.uint8_t {
		return (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(cube.Faces[i])))
	}
	var f C.x5_win_error
	start := w.assetStart()
	span := len(cube.Faces[0])
	ref := C.x5_texture_cube_v1(w.native, C.uint32_t(cube.Size), C.int32_t(format), mips,
		C.size_t(span), facePtr(0), facePtr(1), facePtr(2), facePtr(3), facePtr(4), facePtr(5), &f)
	if ref == nil {
		return cachedTexture{}, errors.New(C.GoString(&f.text[0]))
	}
	w.assetWork.Submit.record(start, len(cube.Faces)*span)
	return cachedTexture{ref: ref, mipCount: cube.Levels, info: SceneTexture{Width: cube.Size, Height: cube.Size}}, nil
}
