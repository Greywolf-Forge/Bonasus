// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentSequenceReference struct {
	interpolator *currentTransformInterpolator
	point3       *currentPoint3Interpolator
	scalar       *currentScalarInterpolator
	other        *currentSourceRootReference
}
type sequenceControllerRef struct {
	controller *currentTimeController
	other      *currentSourceRootReference
}
type sequencePaletteRef struct {
	stringPalette *currentStringPalette
	other         *currentSourceRootReference
}

func (currentSequenceReference) fromRoot(r currentSourceRootReference) currentSequenceReference {
	v := currentSequenceReference{interpolator: r.interpolator, point3: r.point3, scalar: r.scalar}
	if v.root() != r {
		v.other = new(currentSourceRootReference)
		*v.other = r
	}
	return v
}
func (sequenceControllerRef) fromRoot(r currentSourceRootReference) sequenceControllerRef {
	v := sequenceControllerRef{controller: r.controller}
	if v.root() != r {
		v.other = new(currentSourceRootReference)
		*v.other = r
	}
	return v
}
func (sequencePaletteRef) fromRoot(r currentSourceRootReference) sequencePaletteRef {
	v := sequencePaletteRef{stringPalette: r.stringPalette}
	if v.root() != r {
		v.other = new(currentSourceRootReference)
		*v.other = r
	}
	return v
}

func sequenceReference(r currentSourceRootReference) currentSequenceReference {
	return currentSequenceReference{}.fromRoot(r)
}

func (v currentSequenceReference) root() currentSourceRootReference {
	if v.other != nil {
		return *v.other
	}
	return currentSourceRootReference{interpolator: v.interpolator, point3: v.point3, scalar: v.scalar}
}
func (v sequenceControllerRef) root() currentSourceRootReference {
	if v.other != nil {
		return *v.other
	}
	return currentSourceRootReference{controller: v.controller}
}
func (v sequencePaletteRef) root() currentSourceRootReference {
	if v.other != nil {
		return *v.other
	}
	return currentSourceRootReference{stringPalette: v.stringPalette}
}
func (v currentSequenceReference) isNull() bool { return v == (currentSequenceReference{}) }
func (v sequenceControllerRef) isNull() bool    { return v == (sequenceControllerRef{}) }
func (v sequencePaletteRef) isNull() bool       { return v == (sequencePaletteRef{}) }

type sequenceMemberValue[V any] interface {
	root() currentSourceRootReference
	fromRoot(currentSourceRootReference) V
	isNull() bool
}

type sequenceMemberSlot[V sequenceMemberValue[V]] struct {
	value         V
	pendingRetain bool
}

type currentSequenceSlot = sequenceMemberSlot[currentSequenceReference]
type sequenceControllerSlot = sequenceMemberSlot[sequenceControllerRef]
type sequencePaletteSlot = sequenceMemberSlot[sequencePaletteRef]

func (s *sequenceMemberSlot[V]) Set(value currentSourceRootReference) error {
	if s == nil {
		return errors.New("nil SOURCE Sequence owner slot")
	}
	return s.value.root().assign(value, &s.pendingRetain, func(v currentSourceRootReference) { s.value = s.value.fromRoot(v) })
}
func (s *sequenceMemberSlot[V]) releaseMember() error {
	return s.value.root().releaseMember(&s.pendingRetain)
}
func (s sequenceMemberSlot[V]) sourceSlot() currentSourceRootSlot {
	return currentSourceRootSlot{value: s.value.root(), pendingRetain: s.pendingRetain}
}
func (s *sequenceMemberSlot[V]) Clear() error  { return s.Set(currentSourceRootReference{}) }
func (s sequenceMemberSlot[V]) occupied() bool { return s.pendingRetain || !s.value.isNull() }
func (s sequenceMemberSlot[V]) snapshot(m *currentAnimationSnapshot) sequenceMemberSlot[V] {
	s.value = s.value.fromRoot(m.sourceReference(s.value.root()))
	return s
}
