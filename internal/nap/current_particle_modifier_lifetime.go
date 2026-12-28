// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
)

type CurrentParticleModifierReference struct {
	object *currentParticleModifierLifetime
}
type currentParticleModifierLifetime struct {
	kind              string
	references        uint32
	terminal, retired bool
	members           CurrentParticleModifierMembers

	rotationConstructorAxis        NIFVec3
	rotationConstructorAxisPresent bool
}
type CurrentParticleModifierMembers interface{ ReleaseParticleModifierMembers() error }

func currentParticleModifierKind(kind string) bool {
	switch kind {
	case "NiPSysPositionModifier", "NiPSysGrowFadeModifier", "NiPSysBoundUpdateModifier", "NiPSysSpawnModifier",
		"NiPSysAgeDeathModifier", "NiPSysBoxEmitter", "NiPSysCylinderEmitter", "NiPSysSphereEmitter", "NiPSysMeshEmitter",
		"NiPSysGravityModifier", "NiPSysDragModifier", "NiPSysColorModifier", "NiPSysRotationModifier", "NiPSysMeshUpdateModifier", "NiPSysColliderManager":
		return true
	}
	return false
}
func newCurrentParticleModifier(kind string) (CurrentParticleModifierReference, error) {
	if !currentParticleModifierKind(kind) {
		return CurrentParticleModifierReference{}, unsupportedCurrent("Modifier constructor %s requires its typed receiver", kind)
	}
	return CurrentParticleModifierReference{&currentParticleModifierLifetime{kind: kind}}, nil
}
func ConstructNativeParticleModifier(kind string) (CurrentParticleModifierReference, error) {
	return newCurrentParticleModifier(kind)
}
func (r CurrentParticleModifierReference) IsNull() bool { return r.object == nil }
func (r CurrentParticleModifierReference) Type() string {
	if r.object == nil {
		return ""
	}
	return r.object.kind
}
func (r CurrentParticleModifierReference) ReferenceCount() (uint32, error) {
	if r.object == nil {
		return 0, unsupportedCurrent("Modifier has no physical constructor")
	}
	return r.object.references, nil
}
func (r CurrentParticleModifierReference) BindMembers(m CurrentParticleModifierMembers) error {
	if r.object == nil || m == nil || r.object.terminal || r.object.members != nil {
		return errors.New("Modifier payload needs its one live constructor")
	}
	r.object.members = m
	return nil
}

func (r CurrentParticleModifierReference) ConsumeRotationConstructorAxis() (NIFVec3, error) {
	p := r.object
	if p == nil || p.kind != "NiPSysRotationModifier" || p.terminal || p.retired ||
		p.references == 0 || p.members == nil || !p.rotationConstructorAxisPresent {
		return NIFVec3{}, unsupportedCurrent("Rotation constructor Axis has no live unconsumed SOURCE value")
	}
	axis := p.rotationConstructorAxis
	p.rotationConstructorAxis = NIFVec3{}
	p.rotationConstructorAxisPresent = false
	return axis, nil
}

func (r CurrentParticleModifierReference) Retain() error {
	p := r.object
	if p == nil || p.terminal || p.references == math.MaxUint32 {
		return unsupportedCurrent("Modifier retain lacks a live physical count")
	}
	p.references++
	return nil
}
func (r CurrentParticleModifierReference) Release() error {
	p := r.object
	if p == nil {
		return unsupportedCurrent("Modifier release lacks its physical count")
	}
	if p.retired {
		return nil
	}
	if !p.terminal {
		if p.references == 0 {
			return errors.New("Modifier has no releasable reference")
		}
		p.references--
		if p.references != 0 {
			return nil
		}
		p.terminal = true
	}
	if p.members != nil {
		if err := p.members.ReleaseParticleModifierMembers(); err != nil {
			return err
		}
	}
	p.retired = true
	return nil
}
func (v CurrentSourceView) ParticleModifierReference(record int) (CurrentParticleModifierReference, error) {
	if v.stream == nil || v.stream.closed || record < 0 || record >= len(v.stream.records) {
		return CurrentParticleModifierReference{}, errors.New("Modifier lookup requires its active SOURCE table")
	}
	p := v.stream.records[record].particleModifier
	if p.IsNull() || p.object.terminal {
		return CurrentParticleModifierReference{}, fmt.Errorf("SOURCE record%d lacks its typed Modifier constructor", record)
	}
	return p, nil
}
