// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
)

type ordinaryEffectIsolation struct {
	check   func() error
	observe func(ordinaryEffectPreparationRefusal) error
}

type ordinaryEffectFileObserver struct {
	check   func() error
	observe func(TriggeredEffect, error) error
}
type ordinaryEffectPreparationRefusal struct {
	id          int
	preparation nap.CurrentAssetPreparationRefusalInfo
}
type ordinaryEffectEntryBorrow struct {
	entry    *triggeredEffectEntry
	instance *ordinaryEffectInstance
	model    *ordinaryEffectModel
	clock    ordinaryEffectClock
}

func (s *ordinaryEffectSlot) bindPreparationIsolation(c *ordinaryEffectIsolation) *ordinaryEffectIsolation {
	if c == nil {
		return nil
	}
	owner := s.owner
	var entries []ordinaryEffectEntryBorrow
	if owner != nil {
		for _, e := range owner.entries {
			b := ordinaryEffectEntryBorrow{entry: e}
			if e != nil {
				b.instance, _ = e.value.(*ordinaryEffectInstance)
			}
			if b.instance != nil {
				b.model, b.clock = b.instance.model, b.instance.clock
			}
			entries = append(entries, b)
		}
	}
	check := func() error {
		if c.check == nil || c.observe == nil || owner == nil || s.owner != owner || s.failure != nil || s.incomplete != nil || owner.walking || owner.retiring != nil || len(owner.entries) != len(entries) {
			return errors.New("ordinary diagnostic refusal lost its entered physical vector")
		}
		for n, b := range entries {
			if b.entry == nil || owner.entries[n] != b.entry || b.entry.value != b.instance || b.instance == nil || b.model == nil || b.instance.model != b.model || b.instance.clock != b.clock || b.model.retired || b.model.retiring || b.entry.destroyed || b.entry.updateFailure != nil || b.entry.destroyFailure != nil {
				return errors.New("ordinary diagnostic refusal changed an entered physical effect")
			}
		}
		return c.check()
	}

	entered := check()
	return &ordinaryEffectIsolation{observe: c.observe, check: func() error {
		if entered != nil {
			return entered
		}
		return check()
	}}
}

func ordinaryEmptyConstructor(e *ordinaryEffectInstance, id int) bool {
	if e == nil || e.id != id || e.mission != nil || e.clock != newOrdinaryEffectClock() || e.model == nil {
		return false
	}
	m := e.model
	fields := presentation.NewUnitEntityFields()
	fields.Flags = fields.Flags&^0x40 | 0x24
	return m.animation == nil && m.rootOwner.Borrow().IsNull() && m.root == -1 && m.asset == nil && m.origin == nil && m.tree == nil && m.source == nil && m.fields == fields && m.renderClass == 28 && m.defaultSize == -1 && m.spatial == nil && m.spatialOwner == nil && m.canonicalSun.IsNull() && m.visible == nil && m.readVisibilityDD == nil && !m.retiring && !m.retired && m.metadata.CutTrees() == nil && !m.metadata.HasContourGeometry() && !m.metadata.HasNodes()
}

func isolateOrdinaryEffectPreparation(e *ordinaryEffectInstance, request TriggeredEffect, c *ordinaryEffectIsolation, entered error, cause error) (*ordinaryEffectInstance, error) {
	if c == nil {
		return e, cause
	}
	info, certified := nap.CurrentAssetPreparationIsolation(cause)
	if !certified || info.Path != request.Path {
		return e, cause
	}
	if entered != nil {
		return e, errors.Join(cause, entered)
	}
	return retireEmptyOrdinaryEffect(e, request.ID, cause, c.check, func() error {
		return c.observe(ordinaryEffectPreparationRefusal{id: request.ID, preparation: info})
	})
}

func retireEmptyOrdinaryEffect(e *ordinaryEffectInstance, id int, cause error, check, observe func() error) (*ordinaryEffectInstance, error) {
	if err := check(); err != nil {
		return e, errors.Join(cause, err)
	}
	if !ordinaryEmptyConstructor(e, id) {
		return e, errors.Join(cause, errors.New("ordinary diagnostic refusal exceeded its empty constructor prefix"))
	}
	model := e.model

	if err := e.destroy(); err != nil {
		return e, errors.Join(cause, err)
	}
	if e.model != nil || !model.retired || model.retiring {
		return e, errors.Join(cause, errors.New("ordinary diagnostic model retirement did not complete"))
	}
	if err := check(); err != nil {
		return e, errors.Join(cause, err)
	}
	if err := observe(); err != nil {
		return e, errors.Join(cause, err)
	}
	if err := check(); err != nil {
		return e, errors.Join(cause, err)
	}
	return nil, nil
}
