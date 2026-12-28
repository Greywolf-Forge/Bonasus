//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type genericProjectileQueries interface {
	battleMapQueries
	plotPoint(uintptr) ([3]float32, error)
}

func (m *visualGenericMission) projectileTarget(e *ordinaryEffectInstance, source *unitSubRuntime) error {
	if m == nil {
		return errors.New("projectile lost its mission")
	}
	r, ok := m.calls.(visualGenericReceiver)
	if !ok {
		return errors.New("projectile has no mission handler")
	}
	return r.plotProjectileTarget(m.plot, e, source)
}

func (m *visualAirMission) projectileTarget(e *ordinaryEffectInstance, source *unitSubRuntime) error {
	if m == nil || !m.definition.HasPlot || m.plot == 0 {
		return errors.New("air effect lost its SDK mission plot")
	}
	r, ok := m.calls.(visualAirReceiver)
	if !ok {
		return errors.New("air effect lost its physical receiver")
	}
	if err := r.checkProjectileSource(source); err != nil {
		return err
	}
	return m.airProjectile(e, r.plotPoint)
}
func (m *visualAirMission) airProjectile(e *ordinaryEffectInstance, point func(uintptr) ([3]float32, error)) error {
	if e == nil || e.projectile == nil {
		return errors.New("Air mission lost its projectile")
	}
	e.projectile.tail = math.Float32frombits(0x3e808312)
	if (m.definition.Mission == 15 || m.definition.Mission == 39) && m.flags&1 != 0 {
		e.projectile.target = m.target
		return nil
	}
	at, err := point(m.plot)
	if err != nil {
		return err
	}
	e.projectile.target = at
	return nil
}

func (r visualGenericReceiver) plotProjectileTarget(plot uintptr, e *ordinaryEffectInstance, source *unitSubRuntime) error {
	if err := r.checkProjectileSource(source); err != nil {
		return err
	}
	return assignPlotProjectileTarget(plot, e, source, r)
}
func (r visualGenericReceiver) checkProjectileSource(source *unitSubRuntime) error {
	if r.host == nil || source == nil || source.owner == nil || source.owner.host != r.host {
		return errors.New("plot effect lacks its actual Unit owner")
	}
	q := r.host.unitFrameQueries(r.provider, source.owner.binding, source)
	return q.check()
}

func (m *visualGenericMission) assignProjectileTarget(e *ordinaryEffectInstance, source *unitSubRuntime, q genericProjectileQueries) error {
	if m == nil {
		return errors.New("projectile lost its mission")
	}
	return assignPlotProjectileTarget(m.plot, e, source, q)
}

func assignPlotProjectileTarget(plot uintptr, e *ordinaryEffectInstance, source *unitSubRuntime, q genericProjectileQueries) error {
	if e == nil || e.projectile == nil || source == nil || q == nil {
		return errors.New("plot effect lacks its actual projectile/source/getters")
	}
	fallback := &source.local
	var selected nap.CurrentAVReference
	if source.root >= 0 {
		if source.owner == nil || source.owner.tree == nil {
			return errors.New("projectile source root has no scene tree")
		}
		var err error
		selected, err = source.owner.tree.AVReference(source.root)
		if err != nil {
			return err
		}
	}
	point, err := q.plotPoint(plot)
	if err != nil {
		return err
	}
	var first [3]float32
	if selected.IsNull() {
		first = fallback.Translation
	} else {
		tree, object, err := selected.Resolve()
		if err != nil {
			return err
		}
		local, err := tree.Local(object)
		if err != nil {
			return err
		}
		first = local.Translation
	}
	delta := battleDifference(point, first)
	delta, err = battleWrapDelta(q, delta)
	if err != nil {
		return err
	}
	second, err := source.currentLocal()
	if err != nil {
		return err
	}
	var target [3]float32
	for axis := range target {
		target[axis] = float32(pc24.Add(float64(delta[axis]), float64(second.Translation[axis])))
	}

	e.projectile.target = target
	return nil
}

var _ projectileMissionTarget = (*visualGenericMission)(nil)

var _ projectileMissionTarget = (*visualAirMission)(nil)
