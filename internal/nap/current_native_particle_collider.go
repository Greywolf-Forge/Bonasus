// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentNativeParticleColliderProcess struct{ context *nativeInlineCopy }

type CurrentNativeParticleColliderBinding interface {
	BindNativeParticleColliderProcess(CurrentNativeParticleColliderProcess) error
}

func (p CurrentNativeParticleColliderProcess) IsBound() bool { return p.context != nil }

func (p CurrentNativeParticleColliderProcess) RegisterModifier(old, fresh CurrentParticleModifierReference) error {
	if p.context == nil || old.object == nil || old.object.terminal || fresh.object == nil ||
		fresh.object == old.object || fresh.object.terminal || fresh.object.references != 0 || fresh.object.members == nil {
		return errors.New("native Modifier registration lacks its actual raw0 constructor")
	}
	p.context.particleModifierCopies[old.object] = fresh.object
	return nil
}

func (p CurrentNativeParticleColliderProcess) LookupModifier(old CurrentParticleModifierReference) (CurrentParticleModifierReference, bool, error) {
	if p.context == nil || old.object == nil || old.object.terminal {
		return CurrentParticleModifierReference{}, false, errors.New("native Modifier lookup lacks its live physical source/context")
	}
	fresh, hit := p.context.particleModifierCopies[old.object]
	return CurrentParticleModifierReference{object: fresh}, hit, nil
}

func (p CurrentNativeParticleColliderProcess) MarkModifier(old CurrentParticleModifierReference) error {
	if p.context == nil || old.object == nil || old.object.terminal {
		return errors.New("native Modifier Process lacks its live physical source/context")
	}
	p.context.processed[old.object] = true
	return nil
}

func (p CurrentNativeParticleColliderProcess) Copy(old CurrentParticleColliderReference,
	construct func() (CurrentParticleColliderReference, error),
	members func(CurrentParticleColliderReference) error) (CurrentParticleColliderReference, error) {
	c := p.context
	if c == nil || old.object == nil || old.object.terminal || old.object.members == nil || construct == nil || members == nil {
		return CurrentParticleColliderReference{}, errors.New("native Collider Copy lacks its physical source/context/receiver")
	}
	if c.colliderCopying[old.object] {
		return CurrentParticleColliderReference{}, unsupportedCurrent("native Collider Copy reaches a non-terminating owning Next cycle")
	}
	c.colliderCopying[old.object] = true
	defer delete(c.colliderCopying, old.object)
	fresh, err := construct()
	if err != nil {
		return fresh, err
	}
	if fresh.object == nil || fresh.object == old.object || fresh.object.terminal ||
		fresh.object.references != 0 || fresh.object.members == nil {
		return fresh, errors.New("native Collider Copy requires its newly bound raw0 constructor")
	}
	c.colliderCopies[old.object] = fresh.object
	return fresh, members(fresh)
}

func (p CurrentNativeParticleColliderProcess) Process(old CurrentParticleColliderReference,
	base, planar func(CurrentParticleColliderMembers) error) error {
	c := p.context
	if c == nil || old.object == nil || old.object.terminal || old.object.members == nil || base == nil || planar == nil {
		return errors.New("native Collider Process lacks its physical source/context/receiver")
	}
	if c.colliderProcessing[old.object] {
		return unsupportedCurrent("native Collider Process reaches a non-terminating Next cycle")
	}
	c.colliderProcessing[old.object] = true
	defer delete(c.colliderProcessing, old.object)
	c.processed[old.object] = true
	lookupSelf := func() (CurrentParticleColliderMembers, error) {
		fresh, hit := c.colliderCopies[old.object]
		if !hit || fresh == nil || fresh.terminal || fresh.members == nil {
			return nil, errors.New("native Collider Process has no registered physical copy")
		}
		return fresh.members, nil
	}
	fresh, err := lookupSelf()
	if err != nil {
		return err
	}
	if err := base(fresh); err != nil {
		return err
	}
	fresh, err = lookupSelf()
	if err != nil {
		return err
	}
	return planar(fresh)
}
