//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"math"
	"sync/atomic"
	"unsafe"

	"bonasusx5/internal/nap"
)

type residentSkinCPUStream struct {
	pool, requested *GeometryResidency
	borrow          nap.CurrentGeometryDataDrawBorrow
	target          *spatialPart
	writing, last   *currentOrdinarySkinSlot
	slots           map[*currentOrdinarySkinSlot]struct{}
	header          uint32
	ready           atomic.Bool
	closed          bool
}

type currentOrdinarySkinSlot struct {
	owner               *residentSkinCPUStream
	native              *C.x5_unit_mesh_data
	ready               atomic.Bool
	layout              nap.SkinCPUStreamLayout
	positions, normals  []nap.NIFVec3
	points, normalInput [][3]float32
	uv, auxUV           []nap.NIFVec2
	extraUV             [2][][3]float32
	colors              [][4]byte
	released            bool
}

type currentSkinCPUStreamRenderer struct {
	pool   *GeometryResidency
	part   *spatialPart
	active *residentSkinCPUStream
}

var _ nap.SkinCPUStreamRenderer = (*currentSkinCPUStreamRenderer)(nil)
var _ nap.SkinCPUStreamResident = (*residentSkinCPUStream)(nil)
var _ pendingGeometry = (*currentOrdinarySkinSlot)(nil)

func (r *currentSkinCPUStreamRenderer) SkinPaletteEpoch() (uint32, error) {
	return r.pool.SkinPaletteEpoch()
}

func (r *currentSkinCPUStreamRenderer) selectExisting(held nap.GeometryResident) error {
	if held == nil {
		return nil
	}
	d, ok := held.(*residentSkinCPUStream)
	if !ok || d.pool != r.pool || r.part == nil {
		return &nap.UnsupportedCurrent{Operation: "ordinary CPU Skin requires its actual Type2 Data descriptor"}
	}
	if err := d.check(); err != nil {
		return err
	}
	if d.target != nil {
		return errors.New("ordinary CPU Skin descriptor already has a reached draw")
	}
	d.target, r.active = r.part, d
	return nil
}

func (r *currentSkinCPUStreamRenderer) NewSkinCPUStream(borrow nap.CurrentGeometryDataDrawBorrow) (nap.SkinCPUStreamResident, error) {
	if err := r.pool.check(); err != nil {
		return nil, err
	}
	if r.part == nil || r.active != nil || borrow.IsNull() {
		return nil, errors.New("ordinary CPU Skin constructor lost its reached Data/binding")
	}
	if r.pool.skinCPUDataResidents[borrow] != nil {
		return nil, errors.New("ordinary CPU Skin NULL Data slot contradicts its pool registration")
	}
	d := &residentSkinCPUStream{requested: r.pool, borrow: borrow, target: r.part, slots: make(map[*currentOrdinarySkinSlot]struct{})}
	r.active = d
	return d, nil
}

func (r *currentSkinCPUStreamRenderer) finish() {
	if r.active != nil {
		r.active.target, r.active.writing = nil, nil
	}
}

func (r *residentSkinCPUStream) AttachSkinCPUStream(header uint32) error {
	if r == nil || r.pool != nil || r.requested == nil || r.closed {
		return errors.New("ordinary CPU Skin descriptor has no fresh pool attachment")
	}
	p := r.requested
	if err := p.check(); err != nil {
		return err
	}
	held, err := r.borrow.RendererData()
	if err != nil {
		return err
	}
	if held != r || p.skinCPUDataResidents[r.borrow] != nil {
		return errors.New("ordinary CPU Skin pool attachment preceded its physical Data slot")
	}
	r.header, r.pool, r.requested = header, p, nil
	if p.skinCPUDataResidents == nil {
		p.skinCPUDataResidents = make(map[nap.CurrentGeometryDataDrawBorrow]*residentSkinCPUStream)
	}
	p.skinCPUDataResidents[r.borrow] = r
	return nil
}

func (r *residentSkinCPUStream) check() error {
	if r == nil || r.pool == nil {
		return errors.New("ordinary CPU Skin descriptor has no attached pool")
	}
	if err := r.pool.check(); err != nil {
		return err
	}
	if r.closed {
		return nap.ErrCurrentGeometryDrawRetired
	}
	if r.pool.skinCPUDataResidents[r.borrow] != r {
		return errors.New("ordinary CPU Skin lost its physical Data registration")
	}
	return r.borrow.Admit()
}

func (r *residentSkinCPUStream) GeometryReady() bool {
	return r != nil && r.ready.Load()
}

func (r *residentSkinCPUStream) SkinCPUStreamValid() (bool, error) {
	if err := r.check(); err != nil {
		return false, err
	}

	return r.last != nil && !r.last.released && r.last.native != nil, nil
}

func (r *residentSkinCPUStream) BeginSkinCPUStream(layout nap.SkinCPUStreamLayout, dirty uint16) ([]nap.NIFVec3, []nap.NIFVec3, error) {
	if err := r.check(); err != nil {
		return nil, nil, err
	}
	if r.target == nil {
		return nil, nil, errors.New("ordinary CPU Skin stream has no reached draw target")
	}
	fvf, offset := uint32(0x12)|layout.UVCount<<8, uint32(24)
	if r.header&0x00400000 != 0 {
		fvf |= 0x40
		offset += 4
	}
	if layout.UVCount == 0 || layout.UVCount > nap.SkinCPUStreamUVSets ||
		layout.FVF != fvf || layout.Stride != offset+8*layout.UVCount ||
		layout.PositionOffset != 0 || layout.NormalOffset != 12 || layout.UVOffset != offset {
		return nil, nil, &nap.UnsupportedCurrent{Operation: "ordinary CPU Skin requires its qualified P/N/UV declaration"}
	}
	n := int(layout.VertexCount)
	if n == 0 || int64(n) > math.MaxInt32 {
		return nil, nil, errors.New("ordinary CPU Skin stream has invalid vertex extent")
	}
	s := r.target.currentSkin
	if s == nil {
		s = &currentOrdinarySkinSlot{owner: r, layout: layout,
			positions: make([]nap.NIFVec3, n), normals: make([]nap.NIFVec3, n),
			points: make([][3]float32, n), normalInput: make([][3]float32, n)}
		r.slots[s] = struct{}{}
		r.target.currentSkin = s
	} else if s.owner != r || s.released || s.layout != layout {
		return nil, nil, &nap.UnsupportedCurrent{Operation: "ordinary CPU Skin changed its retained stream layout"}
	}
	r.writing = s
	return s.positions, s.normals, nil
}

func (r *residentSkinCPUStream) WriteSkinCPUStreamVertices(uvSets [][]nap.NIFVec2, colors []nap.NIFVec4, dirty uint16) error {
	if err := r.check(); err != nil {
		return err
	}
	s := r.writing
	if s == nil || len(uvSets) != int(s.layout.UVCount) {
		return errors.New("ordinary CPU Skin lost its reached UV declaration")
	}
	if s.layout.FVF&0x40 != 0 && dirty&4 != 0 {
		if len(colors) != len(s.positions) {
			return errors.New("ordinary CPU Skin missing COLOR0")
		}
		if len(s.colors) != len(colors) {
			s.colors = make([][4]byte, len(colors))
		}
		for i, v := range colors {
			s.colors[i] = packedCityColor(v)
		}
	}
	if dirty&8 == 0 {
		return nil
	}

	for set, uv := range uvSets {
		if len(uv) != len(s.positions) {
			return errors.New("ordinary CPU Skin lost its reached UV stream")
		}
		if set > 1 {
			extra := &s.extraUV[set-2]
			if len(*extra) != len(uv) {
				*extra = make([][3]float32, len(uv))
			}
			for i, v := range uv {
				(*extra)[i] = [3]float32{v.X, v.Y}
			}
			continue
		}
		destination := &s.uv
		if set == 1 {
			destination = &s.auxUV
		}
		if len(*destination) != len(uv) {
			*destination = make([]nap.NIFVec2, len(uv))
		}
		copy(*destination, uv)
	}
	return nil
}

func (r *residentSkinCPUStream) CompleteSkinCPUStream(indices []uint16, updateIndices bool) error {
	if err := r.check(); err != nil {
		return err
	}
	s := r.writing
	if s == nil || len(s.uv) != len(s.positions) || (s.layout.FVF&0x40 != 0 && len(s.colors) != len(s.positions)) ||
		(s.layout.UVCount >= 2 && len(s.auxUV) != len(s.positions)) ||
		(s.layout.UVCount == 1 && len(s.auxUV) != 0) ||
		(s.layout.UVCount > 2 && len(s.extraUV[0]) != len(s.positions)) ||
		(s.layout.UVCount > 3 && len(s.extraUV[1]) != len(s.positions)) {
		return errors.New("ordinary CPU Skin completion preceded its actual vertex streams")
	}
	for i, v := range s.positions {
		s.points[i] = [3]float32{v.X, v.Z, -v.Y}
		n := s.normals[i]
		s.normalInput[i] = [3]float32{n.X, n.Y, n.Z}
		for _, stream := range [2][3]float32{s.points[i], s.normalInput[i]} {
			for _, value := range stream {
				if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
					return errors.New("ordinary CPU Skin produced a nonfinite physical stream")
				}
			}
		}
	}
	upload := r.pool.w.borrowSceneCall("", 0)
	defer r.pool.w.releaseSceneCall(upload)
	r.ready.Store(false)
	wasReady := s.ready.Load()
	s.ready.Store(false)
	if s.native == nil {
		if !updateIndices || len(indices) == 0 || len(indices) != int(s.layout.IndexCount) {
			return errors.New("ordinary CPU Skin cold surface lacks its actual index suffix")
		}
		packed := make([]int32, len(indices))
		for i, index := range indices {
			if int(index) >= len(s.positions) {
				return errors.New("ordinary CPU Skin triangle addresses a missing vertex")
			}
			packed[i] = int32(index)
		}
		s.native = C.x5_unit_mesh_data_queue_mutable(r.pool.w.native,
			(*C.float)(unsafe.Pointer(unsafe.SliceData(s.points))),
			(*C.float)(unsafe.Pointer(unsafe.SliceData(s.uv))), (*C.float)(unsafe.Pointer(unsafe.SliceData(s.auxUV))),
			(*C.float)(unsafe.Pointer(unsafe.SliceData(s.normalInput))),
			(*C.float)(unsafe.Pointer(unsafe.SliceData(s.extraUV[0]))), (*C.float)(unsafe.Pointer(unsafe.SliceData(s.extraUV[1]))),
			(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(s.colors))),
			C.size_t(len(s.points)), (*C.int32_t)(unsafe.Pointer(unsafe.SliceData(packed))), C.size_t(len(packed)), &upload.failure)
		if s.native == nil {
			return errors.New(C.GoString(&upload.failure.text[0]))
		}
		r.pool.uploads++
	} else {
		if !wasReady {
			if err := r.pool.FlushGeometry(); err != nil {
				return err
			}
			s.ready.Store(false)
		}

		if C.x5_unit_mesh_data_deformed_update(s.native,
			(*C.float)(unsafe.Pointer(unsafe.SliceData(s.points))),
			(*C.float)(unsafe.Pointer(unsafe.SliceData(s.uv))), (*C.float)(unsafe.Pointer(unsafe.SliceData(s.auxUV))),
			(*C.float)(unsafe.Pointer(unsafe.SliceData(s.normalInput))),
			(*C.float)(unsafe.Pointer(unsafe.SliceData(s.extraUV[0]))), (*C.float)(unsafe.Pointer(unsafe.SliceData(s.extraUV[1]))),
			(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(s.colors))),
			C.size_t(len(s.points)), &upload.failure) == 0 {
			return errors.New(C.GoString(&upload.failure.text[0]))
		}
	}
	r.last = s
	r.pool.discardPending(s)
	r.pool.pending = append(r.pool.pending, s)
	if err := r.pool.FlushGeometry(); err != nil {
		return err
	}
	if !s.ready.Load() {
		return errors.New("ordinary CPU Skin surface did not complete")
	}
	r.target.points, r.target.normalSource = s.points, s.normalInput
	return nil
}

func (s *currentOrdinarySkinSlot) currentVertexData() (*GeometryResidency, *C.x5_unit_mesh_data) {
	if s == nil || s.owner == nil || s.released {
		return nil, nil
	}
	return s.owner.pool, s.native
}
func (s *currentOrdinarySkinSlot) markGeometryReady() {
	s.ready.Store(true)
	if s.owner != nil && s.owner.last == s {
		s.owner.ready.Store(true)
	}
}

func (s *currentOrdinarySkinSlot) nativeData() (*C.x5_unit_mesh_data, error) {
	if s == nil || s.owner == nil || s.released {
		return nil, errors.New("ordinary CPU Skin draw slot has been released")
	}
	if err := s.owner.check(); err != nil {
		return nil, err
	}
	if _, present := s.owner.slots[s]; !present || s.native == nil || !s.ready.Load() {
		return nil, errors.New("ordinary CPU Skin requires its completed native surface")
	}
	return s.native, nil
}
func (s *currentOrdinarySkinSlot) sameNative(mesh *C.x5_unit_mesh) bool {
	native, err := s.nativeData()
	return err == nil && mesh != nil && C.x5_unit_mesh_data_same(native, mesh) != 0
}

func (s *currentOrdinarySkinSlot) release() {
	if s == nil || s.released {
		return
	}
	s.released = true
	s.ready.Store(false)
	if s.owner != nil && s.owner.pool != nil {
		s.owner.pool.discardPending(s)
	}
	if s.native != nil {
		C.x5_unit_mesh_data_drop(s.native)
		s.native = nil
	}
	if s.owner != nil {
		delete(s.owner.slots, s)
		if s.owner.last == s {
			s.owner.ready.Store(false)
			s.owner.last = nil
		}
	}
}

func (r *residentSkinCPUStream) close() {
	if r == nil || r.closed {
		return
	}
	r.closed = true
	r.ready.Store(false)
	r.target, r.writing = nil, nil
	for slot := range r.slots {
		slot.release()
	}
	r.slots, r.last = nil, nil
}
