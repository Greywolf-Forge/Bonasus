// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
)

type CurrentParticleColliderReference struct {
	object *currentParticleColliderLifetime
}
type currentParticleColliderLifetime struct {
	references        uint32
	terminal, retired bool
	members           CurrentParticleColliderMembers
}
type CurrentParticleColliderMembers interface{ ReleaseParticleColliderMembers() error }

func newCurrentParticleCollider() CurrentParticleColliderReference {
	return CurrentParticleColliderReference{object: &currentParticleColliderLifetime{}}
}

func ConstructNativeParticleCollider() CurrentParticleColliderReference {
	return newCurrentParticleCollider()
}

func (r CurrentParticleColliderReference) IsNull() bool { return r.object == nil }
func (r CurrentParticleColliderReference) ReferenceCount() (uint32, error) {
	if r.object == nil {
		return 0, unsupportedCurrent("Collider has no physical constructor")
	}
	return r.object.references, nil
}
func (r CurrentParticleColliderReference) BindMembers(m CurrentParticleColliderMembers) error {
	if r.object == nil || m == nil || r.object.terminal || r.object.members != nil {
		return errors.New("Collider payload needs its one live constructor")
	}
	r.object.members = m
	return nil
}
func (r CurrentParticleColliderReference) Retain() error {
	p := r.object
	if p == nil || p.terminal || p.references == math.MaxUint32 {
		return unsupportedCurrent("Collider retain lacks a live physical count")
	}
	p.references++
	return nil
}
func (r CurrentParticleColliderReference) Release() error {
	p := r.object
	if p == nil {
		return unsupportedCurrent("Collider release lacks its physical count")
	}
	if p.retired {
		return nil
	}
	if !p.terminal {
		if p.references == 0 {
			return errors.New("Collider has no releasable reference")
		}
		p.references--
		if p.references != 0 {
			return nil
		}
		p.terminal = true
	}
	if p.members != nil {
		if err := p.members.ReleaseParticleColliderMembers(); err != nil {
			return err
		}
	}
	p.retired = true
	return nil
}
func (v CurrentSourceView) ParticleColliderReference(record int) (CurrentParticleColliderReference, error) {
	if v.stream == nil || v.stream.closed || record < 0 || record >= len(v.stream.records) {
		return CurrentParticleColliderReference{}, errors.New("Collider lookup requires its active SOURCE table")
	}
	p := v.stream.records[record].particleCollider
	if p.IsNull() || p.object.terminal {
		return p, fmt.Errorf("SOURCE record%d lacks its typed PlanarCollider constructor", record)
	}
	return p, nil
}
