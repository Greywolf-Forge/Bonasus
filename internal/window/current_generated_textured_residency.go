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

type residentGeneratedData struct {
	pool   *GeometryResidency
	borrow nap.CurrentGeometryDataDrawBorrow
	trail  bool
	type1  bool
	slots  map[*currentGeneratedSlot]struct{}
	ready  atomic.Bool
	closed bool
}

type currentGeneratedSlot struct {
	owner                             *residentGeneratedData
	native                            *C.x5_unit_mesh_data
	ready                             atomic.Bool
	vertices, indices                 int
	pendingRevision, uploadedRevision uint64
	released                          bool
	staticGeometry                    bool
}

var _ nap.GeometryResident = (*residentGeneratedData)(nil)
var _ pendingGeometry = (*currentGeneratedSlot)(nil)

func (p *GeometryResidency) acquireGeneratedData(borrow nap.CurrentGeometryDataDrawBorrow, trail bool, consistency uint16) (*residentGeneratedData, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	held, err := borrow.RendererData()
	if err != nil {
		return nil, err
	}

	type1 := !trail && consistency&0xf000 != 0x8000
	if held != nil {
		r, ok := held.(*residentGeneratedData)
		if !ok || r.pool != p || r.borrow != borrow || r.trail != trail || r.type1 != type1 || p.generatedDataResidents[borrow] != r {
			return nil, errors.New("generated Data belongs to another physical renderer descriptor")
		}
		if err = r.check(); err != nil {
			return nil, err
		}
		return r, nil
	}
	if p.generatedDataResidents[borrow] != nil {
		return nil, errors.New("cold generated Data contradicts its attached renderer descriptor")
	}
	if trail {
		if err = borrow.BeginTrailType2(); err != nil {
			return nil, err
		}
	}
	r := &residentGeneratedData{pool: p, borrow: borrow, trail: trail, type1: type1, slots: make(map[*currentGeneratedSlot]struct{})}

	if type1 {
		err = borrow.AttachType1RendererData(r)
	} else {
		err = borrow.AttachType2RendererData(r)
	}
	if err != nil {
		return nil, err
	}
	if p.generatedDataResidents == nil {
		p.generatedDataResidents = make(map[nap.CurrentGeometryDataDrawBorrow]*residentGeneratedData)
	}
	p.generatedDataResidents[borrow] = r
	if trail {
		if err = borrow.FinishTrailType2Attach(r); err != nil {
			return nil, err
		}
	}
	return r, nil
}

func (r *residentGeneratedData) GeometryReady() bool { return r != nil && r.ready.Load() }

func (r *residentGeneratedData) check() error {
	if r == nil || r.pool == nil {
		return errors.New("generated residency has no renderer owner")
	}
	if err := r.pool.check(); err != nil {
		return err
	}
	if r.closed {
		return nap.ErrCurrentGeometryDrawRetired
	}
	if r.pool.generatedDataResidents[r.borrow] != r {
		return errors.New("generated residency lost its physical Data registration")
	}
	held, err := r.borrow.RendererData()
	if err != nil {
		return err
	}
	if held != r {
		return errors.New("generated residency lost its actual Data+3C")
	}
	return nil
}

func (r *residentGeneratedData) newSlot() (*currentGeneratedSlot, error) {
	if err := r.check(); err != nil {
		return nil, err
	}
	slot := &currentGeneratedSlot{owner: r}
	r.slots[slot] = struct{}{}
	r.refreshReady()
	return slot, nil
}

func (r *residentGeneratedData) refreshReady() {
	ready := !r.closed && len(r.slots) != 0
	for slot := range r.slots {
		if slot.released || slot.native == nil || !slot.ready.Load() {
			ready = false
			break
		}
	}
	r.ready.Store(ready)
}

func (s *currentGeneratedSlot) check() error {
	if s == nil || s.owner == nil || s.released {
		return errors.New("generated draw slot has been released")
	}
	if err := s.owner.check(); err != nil {
		return err
	}
	if _, present := s.owner.slots[s]; !present {
		return errors.New("generated draw slot lost its descriptor")
	}
	return nil
}

func fillCurrentGeneratedStreams(draw *nap.CurrentGeneratedTexturedDraw, part *spatialPart) error {
	if draw == nil || part == nil {
		return errors.New("generated draw has no published source streams")
	}
	n := len(draw.Positions)
	if n == 0 || int64(n) > math.MaxInt32 || len(draw.Colors) != n || len(draw.UV) != n ||
		len(draw.Indices) == 0 || int64(len(draw.Indices)) > math.MaxInt32 || len(draw.Indices)%3 != 0 {
		return errors.New("generated draw has inconsistent actual stream extents")
	}
	if draw.IsUnitTrail() {
		if draw.Normals != nil {
			return errors.New("trail transport changed its actual NULL normal buffer")
		}
		part.normalSource = nil
	} else {
		if len(draw.Normals) != n {
			return errors.New("motion transport lost its actual normal buffer")
		}
		if len(part.normalSource) != n {
			part.normalSource = make([][3]float32, n)
		}
	}
	if len(part.points) != n || len(part.colors) != n {
		part.points, part.colors = make([][3]float32, n), make([][4]byte, n)
	}
	for i, point := range draw.Positions {
		part.points[i] = [3]float32{point.X, point.Z, -point.Y}
		if !draw.IsUnitTrail() {
			normal := draw.Normals[i]
			part.normalSource[i] = [3]float32{normal.X, normal.Y, normal.Z}
		}
		part.colors[i] = packedCityColor(draw.Colors[i])
	}

	if draw.IsUnitTrail() {
		for _, point := range part.points {
			for _, value := range point {
				if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
					return errors.New("trail draw has a nonfinite position")
				}
			}
		}
		for _, point := range draw.UV {
			if math.IsNaN(float64(point.X)) || math.IsInf(float64(point.X), 0) ||
				math.IsNaN(float64(point.Y)) || math.IsInf(float64(point.Y), 0) {
				return errors.New("trail draw has a nonfinite UV")
			}
		}
	} else if err := checkCurrentParticleStreams(part.points, part.normalSource, draw.UV, part.colors); err != nil {
		return err
	}
	for _, index := range draw.Indices {
		if index < 0 || int64(index) >= int64(n) {
			return errors.New("generated triangle addresses a missing physical vertex")
		}
	}
	part.indices = draw.Indices
	return nil
}

func (s *currentGeneratedSlot) upload(draw *nap.CurrentGeneratedTexturedDraw, part *spatialPart) error {
	if err := s.check(); err != nil {
		return err
	}
	if draw == nil || s.staticGeometry || !s.owner.borrow.SameOwner(draw.Data) || s.owner.trail != draw.IsUnitTrail() {
		return errors.New("generated upload changed its physical Data")
	}
	if err := fillCurrentGeneratedStreams(draw, part); err != nil {
		return err
	}
	if err := s.uploadStreams(draw.UV, part, draw.ColorRevision); err != nil {
		return err
	}

	if draw.IsUnitTrail() {
		_, err := s.owner.borrow.AcknowledgeTrailStreams(draw.ColorRevision)
		return err
	}
	_, err := s.owner.borrow.AcknowledgeVertexColors(draw.ColorRevision)
	return err
}

func (s *currentGeneratedSlot) uploadStreams(uv []nap.NIFVec2, part *spatialPart, revision uint64) error {
	pool := s.owner.pool
	var failure C.x5_win_error
	if s.native != nil {
		if len(part.points) != s.vertices || len(part.indices) != s.indices {
			return &nap.UnsupportedCurrent{Operation: "generated draw changed its retained native surface extent"}
		}
		if !s.ready.Load() {

			if err := pool.FlushGeometry(); err != nil {
				return err
			}
		}
		s.ready.Store(false)
		s.owner.refreshReady()

		if C.x5_unit_mesh_data_deformed_update(s.native,
			(*C.float)(unsafe.Pointer(unsafe.SliceData(part.points))),
			(*C.float)(unsafe.Pointer(unsafe.SliceData(uv))), nil,
			(*C.float)(unsafe.Pointer(unsafe.SliceData(part.normalSource))), nil, nil,
			(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(part.colors))), C.size_t(len(part.points)), &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
	} else {
		s.native = C.x5_unit_mesh_data_queue_mutable(pool.w.native,
			(*C.float)(unsafe.Pointer(unsafe.SliceData(part.points))),
			(*C.float)(unsafe.Pointer(unsafe.SliceData(uv))), nil,
			(*C.float)(unsafe.Pointer(unsafe.SliceData(part.normalSource))), nil, nil,
			(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(part.colors))), C.size_t(len(part.points)),
			(*C.int32_t)(unsafe.Pointer(unsafe.SliceData(part.indices))), C.size_t(len(part.indices)), &failure)
		if s.native == nil {
			return errors.New(C.GoString(&failure.text[0]))
		}
		s.vertices, s.indices = len(part.points), len(part.indices)
		s.ready.Store(false)
		s.owner.refreshReady()
		pool.uploads++
	}
	s.pendingRevision = revision
	pool.discardPending(s)
	pool.pending = append(pool.pending, s)
	if err := pool.FlushGeometry(); err != nil {
		return err
	}
	if !s.ready.Load() || s.uploadedRevision != revision {
		return errors.New("generated native upload did not complete this publication")
	}
	return nil
}

func (s *currentGeneratedSlot) currentVertexData() (*GeometryResidency, *C.x5_unit_mesh_data) {
	if s == nil || s.owner == nil || s.released || s.owner.closed {
		return nil, nil
	}
	return s.owner.pool, s.native
}

func (s *currentGeneratedSlot) markGeometryReady() {
	s.uploadedRevision = s.pendingRevision
	s.ready.Store(true)
	s.owner.refreshReady()
}

func (s *currentGeneratedSlot) nativeData() (*C.x5_unit_mesh_data, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	if s.native == nil || !s.ready.Load() {
		return nil, errors.New("generated draw requires its completed native storage")
	}
	return s.native, nil
}

func (s *currentGeneratedSlot) sameNative(mesh *C.x5_unit_mesh) bool {
	native, err := s.nativeData()
	return err == nil && mesh != nil && C.x5_unit_mesh_data_same(native, mesh) != 0
}

func (s *currentGeneratedSlot) release() {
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
		s.owner.refreshReady()
	}
}

func (r *residentGeneratedData) close() {
	if r == nil || r.closed {
		return
	}
	r.closed = true
	r.ready.Store(false)
	for slot := range r.slots {
		slot.release()
	}
	r.slots = nil
}
