//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

func (o *visualMissionOwner) patrolVisible(b *entityBinding) (bool, error) {
	ready, err := b.SpatialReady()
	if err != nil || !ready {
		return false, err
	}
	m, err := o.first(missionUnit{sdk: b.sdk, serial: b.Serial})
	air, ok := m.(*visualAirMission)
	return ok && air.definition.Mission == 7, err
}

func (a *WorldAmbience) patrolLayer(h *services, p gamecore.Provider, owner *presentation.EntitySpatialOwner, v ambientScene) (audio.MovingLayer, error) {
	var layer audio.MovingLayer
	radius := 3 * v.PlotSize
	b, err := a.nearestEntity(h, owner, UnitEntity, v.Focus, radius, h.visualMissions.patrolVisible)
	if err != nil || b == nil {
		return layer, err
	}
	rt, err := b.unitSubOwner()
	if err != nil {
		return layer, err
	}
	if rt.tree == nil || rt.parentRoot < 0 {
		return layer, errors.New("patrol lost its registered parent transform")
	}
	transform, err := rt.tree.Local(rt.parentRoot)
	if err != nil {
		return layer, err
	}
	ratio, err := presentation.SoundRatio(transform.Translation, v.Focus, radius)
	if err != nil {
		return layer, err
	}
	if a.camera.NeedsPatrolScript() {
		q, err := h.unitParentQueries(p, b)
		if err != nil {
			return layer, err
		}
		id, err := q.patrolSound()
		if err != nil {
			return layer, err
		}
		if id != -1 {
			var found bool

			layer.Play, found, err = h.tags.NumberedPlay(2, id, [3]float32{-1, -1, -1})
			if err != nil {
				return layer, err
			}
			if !found {
				return layer, fmt.Errorf("SDK patrol script %d is outside the active 3D catalog", id)
			}
		}
	}

	if len(rt.subs) == 0 || rt.subs[0] == nil || rt.subs[0].owner != rt {
		return layer, errors.New("patrol lost its first physical Sub")
	}
	sub := rt.subs[0]
	if err := h.unitFrameQueries(p, b, sub).check(); err != nil {
		return layer, err
	}
	emitter, err := sub.currentLocal()
	if err != nil {
		return layer, err
	}
	for _, axis := range emitter.Translation {
		if !unitSubFinite(axis) {
			return layer, errors.New("nonfinite patrol emitter")
		}
	}
	layer.Hit, layer.Gain, layer.Emitter = true, (1-ratio)*v.Levels.Ambient, emitter.Translation
	return layer, nil
}
