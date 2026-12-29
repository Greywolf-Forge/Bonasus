//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"

	"bonasusx5/internal/nap"
)

func (p *spatialPart) uploadPose(sh *nap.RestShape, slot int, moved bool, normals []nap.NIFVec3) error {
	if p.currentLight != nil && p.normalSource != nil && p.unitMech == nil {
		if len(normals) != len(p.normalSource) {
			return errors.New("animated figure lost its normal stream")
		}
		for i, n := range normals {
			value := [3]float32{n.X, n.Y, n.Z}
			if p.normalSource[i] != value {
				moved = true
				p.normalSource[i] = value
			}
		}
		if moved {
			return uploadSpatialDeformed(p, sh, slot)
		}
		return nil
	}
	if moved {
		var e C.x5_win_error
		if C.x5_unit_mesh_update(p.mesh, (*C.float)(unsafe.Pointer(unsafe.SliceData(p.points))), C.size_t(len(p.points)), &e) == 0 {
			return errors.New(C.GoString(&e.text[0]))
		}
	}
	return nil
}

func uploadSpatialDeformed(p *spatialPart, sh *nap.RestShape, slot int) error {
	n := len(p.points)
	if p.mesh == nil || p.resident != nil || n == 0 || len(sh.Positions) != n {
		return errors.New("deformed private mesh lost its mutable vertex declaration")
	}
	var uv []nap.NIFVec2
	if slot < 0 {
		if slot != -1 || sh.Texturing != nil || len(sh.TextureFiles) != 0 {
			return errors.New("deformed private mesh changed its absent BASE declaration")
		}
	} else {
		if sh.Texturing == nil || slot >= len(sh.Texturing.Textures) {
			return errors.New("deformed private mesh lost its BASE descriptor")
		}
		set := sh.Texturing.Textures[slot].UVSet
		if int(set) >= len(sh.Data.UVSets) || len(sh.Data.UVSets[set]) != n {
			return errors.New("deformed private mesh BASE coordinates changed size")
		}
		uv = sh.Data.UVSets[set]
	}
	for _, stream := range []struct {
		name    string
		count   int
		present bool
	}{
		{"auxiliary UV", len(p.auxUV), p.auxUV != nil}, {"normal", len(p.normalSource), p.normalSource != nil},
		{"tangent", len(p.tangentSource), p.tangentSource != nil}, {"binormal", len(p.binormalSource), p.binormalSource != nil}, {"color", len(p.colors), p.colors != nil},
	} {
		if stream.present && stream.count != n {
			return fmt.Errorf("deformed private mesh %s stream has %d vertices, want %d", stream.name, stream.count, n)
		}
	}
	var e C.x5_win_error
	if C.x5_unit_mesh_deformed_update(p.mesh,
		(*C.float)(unsafe.Pointer(unsafe.SliceData(p.points))),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(uv))),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(p.auxUV))),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(p.normalSource))),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(p.tangentSource))),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(p.binormalSource))),
		(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(p.colors))), C.size_t(n), &e) == 0 {
		return errors.New(C.GoString(&e.text[0]))
	}
	return nil
}
