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

type currentParticleDataKey struct {
	modern nap.CurrentParticleDataDrawBorrow
	legacy nap.CurrentGeometryDataDrawBorrow
}

type residentParticleData struct {
	pool, requested *GeometryResidency
	borrow          nap.CurrentParticleDataDrawBorrow
	legacyBorrow    nap.CurrentGeometryDataDrawBorrow
	slots           map[*currentParticleSlot]struct{}
	header          uint32
	ready           atomic.Bool
	closed          bool
}

func (r *residentParticleData) key() currentParticleDataKey {
	return currentParticleDataKey{modern: r.borrow, legacy: r.legacyBorrow}
}

type currentParticleSlot struct {
	owner    *residentParticleData
	native   *C.x5_unit_mesh_data
	ready    atomic.Bool
	vertices int
	released bool
}

var _ nap.GeometryResident = (*residentParticleData)(nil)
var _ pendingGeometry = (*currentParticleSlot)(nil)

func (p *GeometryResidency) acquireParticleData(borrow nap.CurrentParticleDataDrawBorrow) (*residentParticleData, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	if borrow.IsNull() {
		return nil, errors.New("particle residency lacks its physical Data draw borrow")
	}
	held, err := borrow.RendererData()
	if err != nil {
		return nil, err
	}
	if held != nil {
		r, ok := held.(*residentParticleData)
		if !ok || r.pool != p || r.borrow != borrow || !r.legacyBorrow.IsNull() || r.requested != nil || p.particleDataResidents[currentParticleDataKey{modern: borrow}] != r {
			return nil, errors.New("particle Data belongs to another renderer descriptor")
		}
		if err := r.check(); err != nil {
			return nil, err
		}
		return r, nil
	}
	if p.particleDataResidents[currentParticleDataKey{modern: borrow}] != nil {
		return nil, errors.New("cold particle Data contradicts its attached renderer descriptor")
	}
	r := &residentParticleData{pool: p, borrow: borrow, slots: make(map[*currentParticleSlot]struct{})}
	if err := borrow.AttachRendererData(r); err != nil {
		return nil, err
	}
	if p.particleDataResidents == nil {
		p.particleDataResidents = make(map[currentParticleDataKey]*residentParticleData)
	}
	p.particleDataResidents[currentParticleDataKey{modern: borrow}] = r
	return r, nil
}

func (r *residentParticleData) GeometryReady() bool {
	return r != nil && r.ready.Load()
}

func (r *residentParticleData) check() error {
	if r == nil || r.pool == nil {
		return errors.New("particle residency has no renderer owner")
	}
	if err := r.pool.check(); err != nil {
		return err
	}
	if r.closed {
		if !r.legacyBorrow.IsNull() {
			return nap.ErrCurrentGeometryDrawRetired
		}
		return nap.ErrCurrentParticleDrawRetired
	}
	if r.requested != nil || r.borrow.IsNull() == r.legacyBorrow.IsNull() || r.pool.particleDataResidents[r.key()] != r {
		return errors.New("particle residency lost its physical Data registration")
	}
	if !r.legacyBorrow.IsNull() {
		return r.legacyBorrow.Admit()
	}
	return nil
}

func (r *residentParticleData) newSlot() (*currentParticleSlot, error) {
	if err := r.check(); err != nil {
		return nil, err
	}
	slot := &currentParticleSlot{owner: r}
	r.slots[slot] = struct{}{}
	r.refreshReady()
	return slot, nil
}

func (r *residentParticleData) refreshReady() {
	ready := !r.closed && len(r.slots) != 0
	if ready {
		for slot := range r.slots {
			if slot.released || slot.native == nil || !slot.ready.Load() {
				ready = false
				break
			}
		}
	}
	r.ready.Store(ready)
}

func (r *residentParticleData) close() {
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

func (s *currentParticleSlot) check() error {
	if s == nil || s.owner == nil || s.released {
		return errors.New("particle draw slot has been released")
	}
	if err := s.owner.check(); err != nil {
		return err
	}
	if _, present := s.owner.slots[s]; !present {
		return errors.New("particle draw slot lost its descriptor")
	}
	return nil
}

func checkCurrentParticleStreams(points, normals [][3]float32, uv []nap.NIFVec2, colors [][4]byte) error {
	n := len(points)
	if n == 0 || int64(n) > math.MaxInt32 || len(normals) != n || len(uv) != n || len(colors) != n {
		return errors.New("particle draw has inconsistent native stream extents")
	}
	for _, stream := range [][][3]float32{points, normals} {
		for _, point := range stream {
			for _, value := range point {
				if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
					return errors.New("particle draw has a nonfinite position or normal")
				}
			}
		}
	}
	for _, point := range uv {
		if math.IsNaN(float64(point.X)) || math.IsInf(float64(point.X), 0) ||
			math.IsNaN(float64(point.Y)) || math.IsInf(float64(point.Y), 0) {
			return errors.New("particle draw has a nonfinite UV")
		}
	}
	return nil
}

func (s *currentParticleSlot) queue(points [][3]float32, normals [][3]float32, uv []nap.NIFVec2, colors [][4]byte, indices []int32) (bool, error) {
	if err := s.check(); err != nil {
		return false, err
	}
	if s.native != nil {
		return false, errors.New("particle draw slot already owns its native storage")
	}
	n := len(points)
	if len(indices) == 0 || int64(len(indices)) > math.MaxInt32 || len(indices)%3 != 0 {
		return false, errors.New("particle draw has inconsistent native stream extents")
	}
	if err := checkCurrentParticleStreams(points, normals, uv, colors); err != nil {
		return false, err
	}
	for _, index := range indices {
		if index < 0 || int64(index) >= int64(n) {
			return false, errors.New("particle draw index is outside its native storage")
		}
	}
	pool := s.owner.pool
	var failure C.x5_win_error
	native := C.x5_particle_mesh_data_queue(pool.w.native,
		(*C.float)(unsafe.Pointer(unsafe.SliceData(points))),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(normals))),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(uv))),
		(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(colors))), C.size_t(n),
		(*C.int32_t)(unsafe.Pointer(unsafe.SliceData(indices))), C.size_t(len(indices)), &failure)
	if native == nil {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	s.native, s.vertices = native, n
	s.ready.Store(false)
	s.owner.refreshReady()
	pool.pending = append(pool.pending, s)
	pool.uploads++
	return true, nil
}

func (s *currentParticleSlot) update(points, normals [][3]float32, uv []nap.NIFVec2, colors [][4]byte) error {
	native, err := s.nativeData()
	if err != nil {
		return err
	}
	if len(points) != s.vertices {
		return errors.New("particle update changed its native storage capacity")
	}
	if err := checkCurrentParticleStreams(points, normals, uv, colors); err != nil {
		return err
	}
	var failure C.x5_win_error
	if C.x5_particle_mesh_data_update(native,
		(*C.float)(unsafe.Pointer(unsafe.SliceData(points))),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(normals))),
		(*C.float)(unsafe.Pointer(unsafe.SliceData(uv))),
		(*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(colors))), C.size_t(len(points)), &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return nil
}

func (s *currentParticleSlot) currentVertexData() (*GeometryResidency, *C.x5_unit_mesh_data) {
	if s == nil || s.owner == nil || s.released || s.owner.closed {
		return nil, nil
	}
	return s.owner.pool, s.native
}

func (s *currentParticleSlot) markGeometryReady() {
	s.ready.Store(true)
	s.owner.refreshReady()
}

func (s *currentParticleSlot) nativeData() (*C.x5_unit_mesh_data, error) {
	if err := s.check(); err != nil {
		return nil, err
	}
	if s.native == nil || !s.ready.Load() {
		return nil, errors.New("particle draw requires its completed native storage")
	}
	return s.native, nil
}

func (s *currentParticleSlot) sameNative(mesh *C.x5_unit_mesh) bool {
	native, err := s.nativeData()
	return err == nil && mesh != nil && C.x5_unit_mesh_data_same(native, mesh) != 0
}

func (s *currentParticleSlot) release() {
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

func (p *GeometryResidency) NewLegacyParticleData(borrow nap.CurrentGeometryDataDrawBorrow) (nap.CurrentLegacyParticleResident, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	if err := borrow.Admit(); err != nil {
		return nil, err
	}
	held, err := borrow.RendererData()
	if err != nil {
		return nil, err
	}
	key := currentParticleDataKey{legacy: borrow}
	if held != nil || p.particleDataResidents[key] != nil {
		return nil, errors.New("legacy particle allocator requires its cold physical Data slot")
	}
	return &residentParticleData{requested: p, legacyBorrow: borrow, slots: make(map[*currentParticleSlot]struct{})}, nil
}

func (r *residentParticleData) AttachLegacyParticleData(header uint32) error {
	if r == nil || r.pool != nil || r.requested == nil || r.closed ||
		!r.borrow.IsNull() || r.legacyBorrow.IsNull() {
		return errors.New("legacy particle descriptor has no fresh pool attachment")
	}
	p := r.requested
	if err := p.check(); err != nil {
		return err
	}
	held, err := r.legacyBorrow.RendererData()
	if err != nil {
		return err
	}
	if held != r || p.particleDataResidents[r.key()] != nil {
		return errors.New("legacy particle pool attachment preceded its physical Data slot")
	}
	r.header, r.pool, r.requested = header, p, nil
	if p.particleDataResidents == nil {
		p.particleDataResidents = make(map[currentParticleDataKey]*residentParticleData)
	}
	p.particleDataResidents[r.key()] = r
	return nil
}

func (r *residentParticleData) ValidateLegacyParticleData(borrow nap.CurrentGeometryDataDrawBorrow) error {
	if r == nil || !r.borrow.IsNull() || borrow.IsNull() || r.legacyBorrow != borrow {
		return errors.New("legacy particle Data reached a foreign typed descriptor")
	}
	return r.check()
}

var _ nap.CurrentLegacyParticleRenderer = (*GeometryResidency)(nil)
var _ nap.CurrentLegacyParticleResident = (*residentParticleData)(nil)
