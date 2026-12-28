// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func (e *ParticleInstance) bindSourceParticleColliders(view nap.CurrentSourceView) error {
	for _, record := range view.Walk.Records {
		if record.Type != "NiPSysPlanarCollider" {
			continue
		}
		s := e.colliders[int32(record.Index)]
		if s == nil || !s.physical.IsNull() || s.snapshot {
			return errors.New("Planar SOURCE binding lacks its one fresh typed suffix")
		}
		ref, err := view.ParticleColliderReference(int(record.Index))
		if err != nil {
			return err
		}
		if err := ref.BindMembers(s); err != nil {
			return err
		}
		s.physical = ref
	}
	return nil
}

func (m *particleColliderManagerCurrent) setFirst(first *particlePlanarCurrent) error {
	if m == nil || m.parent == nil || m.parent.colliderManagers[m.modifier] != m ||
		m.parent.modifierLinks.physical[m.modifier].IsNull() || m.parent.modifierLinks.payloads[m.modifier] == nil {
		return errors.New("ColliderManager First requires its live physical receiver")
	}
	if n, err := m.parent.modifierLinks.physical[m.modifier].ReferenceCount(); err != nil || n == 0 {
		return errors.New("ColliderManager First requires its live physical receiver")
	}
	var old *particlePlanarCurrent
	if m.state.first != nil {
		var ok bool
		old, ok = m.state.first.(*particlePlanarCurrent)
		if !ok {
			return errors.New("ColliderManager First lacks a typed Planar owner")
		}
	}
	if old == first {
		return nil
	}
	if first != nil && (first.physical.IsNull() || first.snapshot) {
		return errors.New("ColliderManager First requires its actual SOURCE header")
	}
	if old != nil {
		if err := old.physical.Release(); err != nil {
			return err
		}
	}
	m.state.first = nil
	if first != nil {
		m.state.first = first
		return first.physical.Retain()
	}
	return nil
}
func (s *particlePlanarCurrent) setNext(next *particlePlanarCurrent) error {
	if s == nil || s.parent == nil || s.snapshot || s.physical.IsNull() {
		return errors.New("Collider Next requires its live physical receiver")
	}
	if n, err := s.physical.ReferenceCount(); err != nil || n == 0 {
		return errors.New("Collider Next requires its live physical receiver")
	}
	if s.next == next {
		return nil
	}
	if next != nil && (next.physical.IsNull() || next.snapshot) {
		return errors.New("Collider Next requires its actual SOURCE header")
	}
	if s.next != nil {
		if err := s.next.physical.Release(); err != nil {
			return err
		}
	}
	s.next = next
	if next != nil {
		return next.physical.Retain()
	}
	return nil
}

func (e *ParticleInstance) releaseCurrentColliderManager(id int32) error {
	m := e.colliderManagers[id]
	if m == nil {
		return fmt.Errorf("ColliderManager%d terminal lacks its typed suffix", id)
	}
	if m.state.first == nil {
		return nil
	}
	first, ok := m.state.first.(*particlePlanarCurrent)
	if !ok {
		return errors.New("ColliderManager terminal lacks its actual First owner")
	}
	return first.physical.Release()
}

func (s *particlePlanarCurrent) ReleaseParticleColliderMembers() error {
	if s == nil || s.physical.IsNull() || s.snapshot {
		return errors.New("Planar terminal lacks its actual SOURCE header")
	}
	if s.next != nil {
		if err := s.next.physical.Release(); err != nil {
			return err
		}
	}
	s.retired = true
	return nil
}
