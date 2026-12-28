//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "water_native.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

type waterConsumerBinding struct {
	materialRID                      uint64
	instance, mesh, material, shader uint64
	texture                          [2]uint64
}

func waterSamplerNames() [2]string { return [2]string{"water_mirror", "water_below"} }

func (full *fullWaterMaterial) shareRegionMaterial(part *spatialPart, g plotGeometry, peer *spatialPart) error {
	if part == nil || part.node == nil || part.mesh != nil || part.material != nil ||
		len(g.point) == 0 || len(g.point) != len(g.uv) || len(g.light) != 0 && len(g.light) != len(g.point) ||
		len(g.rgb) != 0 || len(g.colors) != 0 || len(g.indices) == 0 {
		return errors.New("shared Water requires a fresh canonical region")
	}
	before, err := full.observeConsumerBinding(peer)
	if err != nil {
		return err
	}
	var failure C.x5_win_error
	part.mesh = C.x5_water_region_mesh_v1(full.program.native, unsafe.Pointer(part.node), peer.mesh,
		(*C.float)(unsafe.Pointer(unsafe.SliceData(g.point))), (*C.float)(unsafe.Pointer(unsafe.SliceData(g.uv))),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(g.light))), C.size_t(len(g.point)),
		(*C.int32_t)(unsafe.Pointer(unsafe.SliceData(g.indices))), C.size_t(len(g.indices)), &failure)
	if part.mesh == nil {
		return errors.New(C.GoString(&failure.text[0]))
	}
	part.material = peer.material
	after, err := full.observeConsumerBinding(part)
	if err != nil {
		return err
	}
	if after.mesh == before.mesh || after.instance == before.instance || after.material != before.material ||
		after.materialRID != before.materialRID || after.shader != before.shader || after.texture != before.texture {
		return errors.New("shared Water lost its independent mesh or borrowed material")
	}
	return nil
}

func (full *fullWaterMaterial) observeConsumerBinding(part *spatialPart) (waterConsumerBinding, error) {
	var zero waterConsumerBinding
	if full == nil || full.retiring || part == nil || part.node == nil {
		return zero, errors.New("Water consumer has no live region")
	}
	if err := full.program.requireMaterial(part); err != nil {
		return zero, err
	}
	w := full.program.window
	for i := range full.targets {
		if !full.targets[i].samplerReady() {
			return zero, errors.New("Water sampler has no completed target constructor")
		}
	}
	var live C.x5_water_consumer_v1
	var failure C.x5_win_error
	var ok C.int
	err := w.withNativeCall(func() {
		ok = C.x5_water_read_consumer_v1(w.native, unsafe.Pointer(part.node), unsafe.Pointer(part.material),
			full.targets[0].native, full.targets[1].native, &live, &failure)
	})
	if ok == 0 {
		return zero, errors.Join(err, fmt.Errorf("read active Water surface: %s", C.GoString(&failure.text[0])))
	}
	if err != nil {
		return zero, err
	}
	b := waterConsumerBinding{
		instance: uint64(live.instance), mesh: uint64(live.mesh), material: uint64(live.material),
		materialRID: uint64(live.material_rid), shader: uint64(live.shader),
	}
	if b.instance == 0 || live.active == 0 || live.material != live.active {
		return zero, errors.New("Water surface does not use its bound material")
	}
	if b.materialRID == 0 {
		return zero, errors.New("Water material has no RenderingServer RID")
	}
	if b.mesh == 0 || b.shader == 0 {
		return zero, errors.New("Water consumer lost its mesh or shader")
	}
	for i, name := range waterSamplerNames() {
		b.texture[i] = uint64(live.sampled[i])
		if live.expected[i] == 0 || live.sampled[i] != live.expected[i] {
			return zero, fmt.Errorf("Water sampler %s differs from its owned target", name)
		}
	}
	if b.texture[0] == b.texture[1] {
		return zero, errors.New("Water samplers alias one texture")
	}
	return b, nil
}
