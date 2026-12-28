// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"
)

type meshReference[T comparable] struct{ assign func(*T, T) error }

func (r meshReference[T]) put(slot *T, value T) error {
	if *slot == value {
		return nil
	}
	if r.assign == nil {
		return errors.New("mesh emitter lacks its physical reference assignment")
	}
	return r.assign(slot, value)
}

type meshPointerArray[T comparable] struct {
	slots             []T
	size, count, grow uint16
}

func (a *meshPointerArray[T]) reserve(capacity uint32, refs meshReference[T]) error {
	if capacity > math.MaxUint16 || int(a.size) > len(a.slots) {
		return errors.New("mesh array exceeds qualified native WORD allocation")
	}
	if int(capacity) == len(a.slots) {
		return nil
	}
	var zero T
	if capacity < uint32(a.size) {
		for i := int(capacity); i < int(a.size); i++ {
			if a.slots[i] != zero {
				if err := refs.put(&a.slots[i], zero); err != nil {
					return err
				}
				a.count--
			}
		}
		a.size = uint16(capacity)
	}
	old := a.slots
	if capacity == 0 {
		a.slots = nil
	} else {
		a.slots = make([]T, capacity)
	}
	for i := 0; i < int(a.size); i++ {
		if err := refs.put(&a.slots[i], old[i]); err != nil {
			return err
		}
	}
	for i := len(old) - 1; i >= 0; i-- {
		if err := refs.put(&old[i], zero); err != nil {
			return err
		}
	}
	return nil
}

func (a *meshPointerArray[T]) set(index uint32, value T, refs meshReference[T]) error {
	if uint64(index) >= uint64(len(a.slots)) {
		return nil
	}
	var zero T
	if index >= uint32(a.size) {
		a.size = uint16(index + 1)
		if value != zero {
			a.count++
		}
	} else if value != zero && a.slots[index] == zero {
		a.count++
	} else if value == zero && a.slots[index] != zero {
		a.count--
	}
	return refs.put(&a.slots[index], value)
}

func (a *meshPointerArray[T]) add(value T, refs meshReference[T]) error {
	var zero T
	if value == zero {
		return nil
	}
	if int(a.size) > len(a.slots) {
		return errors.New("mesh array active size exceeds physical allocation")
	}
	for i := 0; i < int(a.size); i++ {
		if a.slots[i] == zero {
			if err := refs.put(&a.slots[i], value); err != nil {
				return err
			}
			a.count++
			return nil
		}
	}
	index := uint32(a.size)
	if int(index) >= len(a.slots) {
		if err := a.reserve(index+uint32(a.grow), refs); err != nil {
			return err
		}
	}
	return a.set(index, value, refs)
}

type meshEmitterMemory[G, H comparable] struct {
	geometry meshReference[G]
	helper   meshReference[H]

	newHelper func(G) (H, error)

	keep func(G, uint8) error
}

type meshEmitterSlots[G, H comparable] struct {
	meshes  meshPointerArray[G]
	helpers meshPointerArray[H]

	helperConstruction         H
	velocityMode, emissionMode uint32
	direction                  [3]float32
}

func newMeshEmitterSlots[G, H comparable](direction [3]float32) *meshEmitterSlots[G, H] {
	return &meshEmitterSlots[G, H]{
		meshes:  meshPointerArray[G]{slots: make([]G, 1), grow: 2},
		helpers: meshPointerArray[H]{grow: 1}, direction: direction,
	}
}

func (s *meshEmitterSlots[G, H]) add(value G, memory meshEmitterMemory[G, H]) error {
	var zeroG G
	var zeroH H
	if s.helperConstruction != zeroH {
		return errors.New("Mesh AddMesh cannot replay an unfinished helper local")
	}
	if value == zeroG {
		return nil
	}
	var geometry G
	if err := memory.geometry.put(&geometry, value); err != nil {
		return err
	}
	if err := s.meshes.add(geometry, memory.geometry); err != nil {
		return err
	}
	if err := memory.geometry.put(&geometry, zeroG); err != nil {
		return err
	}
	if memory.newHelper == nil {
		return errors.New("mesh emitter lacks its physical helper constructor")
	}
	helper, err := memory.newHelper(value)

	s.helperConstruction = helper
	if err != nil {
		return err
	}
	if helper == zeroH {
		return errors.New("mesh helper allocation is outside the successful-allocation contract")
	}
	var held H
	if err = memory.helper.put(&held, helper); err != nil {
		return err
	}
	if err = s.helpers.add(held, memory.helper); err != nil {
		return err
	}
	if err = memory.helper.put(&held, zeroH); err != nil {
		return err
	}
	s.helperConstruction = zeroH
	if memory.keep == nil {
		return errors.New("mesh emitter lacks the current GeometryData KeepFlags setter")
	}
	return memory.keep(value, 0x33)
}

func (s *meshEmitterSlots[G, H]) link(count uint32, next func() (G, error), memory meshEmitterMemory[G, H]) error {
	if count == 0 {
		return nil
	}
	if next == nil {
		return errors.New("mesh Link lacks its physical queued resolver")
	}
	if err := s.meshes.reserve(count, memory.geometry); err != nil {
		return err
	}
	for i := uint32(0); i < count; i++ {
		value, err := next()
		if err != nil {
			return err
		}
		if err = s.add(value, memory); err != nil {
			return err
		}
	}
	return nil
}

func (s *meshEmitterSlots[G, H]) copyNative(dst *meshEmitterSlots[G, H], refs meshReference[G]) error {
	if s == nil || dst == nil {
		return errors.New("mesh native copy lacks source/destination")
	}
	if err := dst.meshes.reserve(uint32(s.meshes.size), refs); err != nil {
		return err
	}
	dst.velocityMode, dst.emissionMode, dst.direction = s.velocityMode, s.emissionMode, s.direction
	return nil
}

func (s *meshEmitterSlots[G, H]) processNative(dst *meshEmitterSlots[G, H], mapped func(G) (G, bool, error), memory meshEmitterMemory[G, H]) error {
	if s == nil || dst == nil || mapped == nil {
		return errors.New("mesh native processing lacks physical clone context")
	}
	var zero G
	for i := 0; i < int(s.meshes.count); i++ {
		if i >= len(s.meshes.slots) {
			return fmt.Errorf("mesh native clone physical read %d outside allocation", i)
		}
		value := s.meshes.slots[i]
		if value == zero {
			continue
		}
		next, found, err := mapped(value)
		if err != nil {
			return err
		}
		if !found {
			next = value
		}
		if err = dst.add(next, memory); err != nil {
			return err
		}
	}
	return nil
}

func (s *meshEmitterSlots[G, H]) snapshot(mapG func(G) (G, error), mapH func(H) (H, error)) (*meshEmitterSlots[G, H], error) {
	if s == nil {
		return nil, nil
	}
	if mapG == nil || mapH == nil {
		return nil, errors.New("mesh snapshot lacks its physical graph remap")
	}
	out := *s
	var err error
	if out.meshes.slots, err = meshSnapshotSlots(s.meshes.slots, mapG); err != nil {
		return nil, err
	}
	if out.helpers.slots, err = meshSnapshotSlots(s.helpers.slots, mapH); err != nil {
		return nil, err
	}
	var zeroH H
	if s.helperConstruction != zeroH {
		if out.helperConstruction, err = mapH(s.helperConstruction); err != nil {
			return nil, err
		}
	}
	return &out, nil
}

func meshSnapshotSlots[T comparable](slots []T, mapped func(T) (T, error)) ([]T, error) {
	if slots == nil {
		return nil, nil
	}
	out := make([]T, len(slots))
	var zero T
	for i, value := range slots {
		if value == zero {
			continue
		}
		next, err := mapped(value)
		if err != nil {
			return nil, err
		}
		out[i] = next
	}
	return out, nil
}
