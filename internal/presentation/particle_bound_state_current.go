// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type particleBoundCurrent struct {
	skip   uint16
	index  uint16
	buffer *particleBoundBuffer
}

type particleBoundBuffer struct {
	buckets []nap.NIFBoundingSphere
	retired bool
}

func (b *particleBoundBuffer) retire() error {
	if b == nil {
		return nil
	}
	if b.retired {
		return errors.New("Bound buffer retirement reached a freed resource")
	}
	b.retired = true
	b.buckets = nil
	return nil
}

func (b *particleBoundBuffer) bucket(index uint32) (*nap.NIFBoundingSphere, error) {
	if b == nil || b.retired {
		return nil, errors.New("Bound bucket access lacks a live buffer")
	}
	if uint64(index) >= uint64(len(b.buckets)) {
		return nil, fmt.Errorf("Bound bucket %d exceeds its live allocation", index)
	}
	return &b.buckets[index], nil
}

func (s *particleBoundCurrent) setSkip(raw uint16) error {
	if s == nil {
		return errors.New("Bound SetSkip lacks its physical payload")
	}
	old := s.buffer
	s.skip = raw
	if err := old.retire(); err != nil {
		return err
	}
	count := int(int16(raw))
	if count <= 1 {
		count = 1
	}
	next := &particleBoundBuffer{buckets: make([]nap.NIFBoundingSphere, count)}
	s.buffer = next
	for i := range next.buckets {

		next.buckets[i].Center.X = 0
		next.buckets[i].Center.Y = 0
		next.buckets[i].Center.Z = 0
		next.buckets[i].Radius = 0
	}
	return nil
}

func (e *ParticleInstance) currentBound(record int32) (*particleBoundCurrent, error) {
	if e == nil {
		return nil, errors.New("Bound receiver has no CURRENT particle instance")
	}
	physical, exists := e.modifierLinks.physical[record]
	if !exists || physical.IsNull() || physical.Type() != "NiPSysBoundUpdateModifier" {
		return nil, fmt.Errorf("Bound modifier %d lacks its actual physical receiver", record)
	}
	payload := e.modifierLinks.payloads[record]
	if payload == nil || payload.instance != e || payload.record != record || payload.nameFreed {
		return nil, fmt.Errorf("Bound modifier %d lacks its live physical payload", record)
	}
	return &payload.bound, nil
}

func (e *ParticleInstance) copyNativeBound(source *ParticleInstance, record int32) error {
	old, err := source.currentBound(record)
	if err != nil {
		return err
	}
	raw := old.skip
	fresh, err := e.currentBound(record)
	if err != nil {
		return err
	}
	return fresh.setSkip(raw)
}
