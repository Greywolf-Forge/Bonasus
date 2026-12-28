//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "ambience.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"sync/atomic"
	"unsafe"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

type WorldAmbience struct {
	camera         *audio.AmbientCamera
	selection      soundscapeSelection
	view           atomic.Pointer[presentation.AmbientView]
	river, goody   audio.Play
	rivers, cities ambientIndex
	scratch        []*presentation.EntitySpatialEntry
}

func (a *WorldAmbience) ObserveAmbience(view presentation.AmbientView, ok bool) {
	if a == nil {
		return
	}

	if !ok || view.PlotSize <= 0 {
		a.view.Store(nil)
		return
	}

	if old := a.view.Load(); old == nil || *old != view {
		snapshot := view
		a.view.Store(&snapshot)
	}
}

func (a *WorldAmbience) Advance(p gamecore.Provider, delta float32) error {
	if a == nil {
		return nil
	}
	snapshot := a.view.Load()
	if snapshot == nil {
		return nil
	}
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if !h.plots.live || h.done || h.worldAudio.disabled || !h.output.Ready() {
		return nil
	}
	start, err := readMainCameraScalar(p, mainCameraStartDistance)
	if err != nil {
		return err
	}
	sky, err := h.detailFader(p, "DF_SKY")
	if err != nil {
		return err
	}
	keys, err := sky.keysNow()
	if err != nil {
		return err
	}
	levels, valid, err := presentation.AppliedAmbientLevels(snapshot.Zoom, snapshot.Maximum, start, keys[0].At, func() (float32, error) {
		return readMainCameraScalar(p, mainCameraMinimumDistance)
	})
	if err != nil {
		return err
	}
	a.camera.ObserveCloud(levels.Cloud, valid)
	if !valid {
		return nil
	}
	view := ambientScene{snapshot, levels}
	owner, err := h.currentEntitySpatial()
	if err != nil {
		return err
	}
	var frame audio.WorldMix
	var enabled bool
	frame.Environment, enabled = a.camera.Environment()
	if enabled && a.river.ScriptID != "" && view.Rivers != nil {
		frame.River, err = a.riverLayer(h, p, owner, view)
		if err != nil {
			return fmt.Errorf("ambient river: %w", err)
		}
	} else {
		a.rivers.query = nil
	}
	if enabled && len(h.visualMissions.entries) != 0 {
		frame.Patrol, err = a.patrolLayer(h, p, owner, view)
		if err != nil {
			return fmt.Errorf("ambient patrol: %w", err)
		}
	}
	if enabled || !h.soundtrack.muted {
		if err = a.cityLayers(h, p, owner, view, &frame, enabled); err != nil {
			return fmt.Errorf("ambient city: %w", err)
		}
	}
	if !h.soundtrack.muted && a.goody.ScriptID != "" {
		frame.Goody, err = a.goodyLayer(h, p, owner, view)
		if err != nil {
			return fmt.Errorf("ambient improvement: %w", err)
		}
	}
	if enabled {
		frame.Environment.Gain = view.Levels.Ambient
		frame.Environment.Terrain, err = a.plotSoundscape(h, p, view.Focus, frame.Environment.Generation, delta)
		if err != nil {
			return fmt.Errorf("ambient terrain: %w", err)
		}
	}
	if !h.soundtrack.main && !h.soundtrack.custom {
		frame.Soundtrack, frame.SoundtrackGain = h.soundtrack.current, view.Levels.Soundtrack
	}
	a.camera.ObserveWorld(frame)
	return nil
}

type ambientScene struct {
	*presentation.AmbientView
	Levels presentation.AmbientLevels
}

type ambientIndex struct{ query *presentation.AmbientQuery }

func (i *ambientIndex) nearest(p gamecore.Provider, owner *presentation.EntitySpatialOwner, field *presentation.AmbientField, focus [3]float32, radius float32, visible func(*presentation.AmbientSource) (bool, error)) (*presentation.AmbientSource, error) {
	if field == nil {
		i.query = nil
		return nil, nil
	}
	if !i.query.Matches(field) {
		q, err := owner.AmbientQuery(field, func() (float32, error) { return detailFloat(p, "EFFECT_DEFAULT_SIZE") })
		if err != nil {
			return nil, err
		}
		i.query = q
	}
	return i.query.Nearest(focus, radius, visible)
}

func (a *WorldAmbience) riverLayer(h *services, p gamecore.Provider, owner *presentation.EntitySpatialOwner, v ambientScene) (audio.DirectLayer, error) {
	var layer audio.DirectLayer
	radius := 2 * v.PlotSize
	best, err := a.rivers.nearest(p, owner, v.Rivers, v.Focus, radius, func(src *presentation.AmbientSource) (bool, error) {
		var holder unsafe.Pointer
		var visible C.int
		var f C.x5_failure
		if C.x5_ambient_river(p.Handle, p.Base, C.int(src.X), C.int(src.Y), &holder, &visible, &f) == 0 {
			return false, errors.New(C.GoString(&f.text[0]))
		}
		if err := Check(p); err != nil {
			return false, err
		}
		current := h.plots.handles[holder]
		return visible != 0 && current != nil && current.Serial == src.Serial && current.river != nil && !current.Hidden && current.river.Root == src.Origin, nil
	})
	if err != nil || best == nil {
		return layer, err
	}
	ratio, err := presentation.SoundRatio(best.Origin, v.Focus, radius)
	if err != nil {
		return layer, err
	}
	return audio.DirectLayer{Hit: true, Play: a.river, Gain: (1 - ratio) * v.Levels.Ambient}, nil
}

func (a *WorldAmbience) cityLayers(h *services, p gamecore.Provider, owner *presentation.EntitySpatialOwner, v ambientScene, frame *audio.WorldMix, enabled bool) error {
	radius := 3 * v.PlotSize
	binding := func(src *presentation.AmbientSource) *entityBinding {
		b := h.entities.cityBar.bodies[src.Serial]
		if b == nil || b.Serial != src.Serial || b.Removed || b.Kind != CityEntity || b.CityBody == nil || b.CityBody.Origin != src.Origin || b.sdk == 0 || h.entities.byHolder[h.entities.bySDK[b.sdk]] != b {
			return nil
		}
		return b
	}
	best, err := a.cities.nearest(p, owner, v.Cities, v.Focus, radius, func(src *presentation.AmbientSource) (bool, error) {
		b := binding(src)
		if b == nil {
			return false, nil
		}
		var visible C.int
		var f C.x5_failure
		if C.x5_ambient_city_visible(p.Handle, p.Base, C.uintptr_t(b.sdk), &visible, &f) == 0 {
			return false, errors.New(C.GoString(&f.text[0]))
		}
		return visible != 0, Check(p)
	})
	if err != nil || best == nil {
		return err
	}
	b := binding(best)
	if b == nil {
		return errors.New("city binding changed during ambient query")
	}
	ratio, err := presentation.SoundRatio(best.Origin, v.Focus, radius)
	if err != nil {
		return err
	}
	gain := (1 - ratio) * v.Levels.City
	var id C.int
	var f C.x5_failure
	if enabled {
		env := &frame.Environment
		env.CityRatio = ratio
		env.City.Hit, env.City.Gain = true, gain
		if a.camera.NeedsCitySoundscape() {
			if C.x5_ambient_city_soundscape(p.Handle, p.Base, C.uintptr_t(b.sdk), &id, &f) == 0 {
				return errors.New(C.GoString(&f.text[0]))
			}
			env.City.Play, err = h.soundscapePlay(p, id)
			if err != nil {
				return err
			}
		}
	}
	if h.soundtrack.muted {
		return nil
	}
	layer := &frame.CityMusic
	layer.Hit, layer.Gain = true, 2*gain
	if C.x5_ambient_city_music(p.Handle, p.Base, C.uintptr_t(b.sdk), &id, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if err = Check(p); err != nil {
		return err
	}
	if id >= 0 {
		var found bool
		layer.Play, found, err = h.tags.NumberedPlay(1, int32(id), [3]float32{})
		if err == nil && !found {
			return fmt.Errorf("SDK city music script %d is outside the active 2D catalog", int(id))
		}
	}
	return err
}

func (a *WorldAmbience) nearestEntity(h *services, owner *presentation.EntitySpatialOwner, kind EntityKind, focus [3]float32, radius float32, eligible func(*entityBinding) (bool, error)) (*entityBinding, error) {
	defer func() { clear(a.scratch); a.scratch = a.scratch[:0] }()
	err := owner.QueryAppend([2]float32(focus[:2]), radius, func(entry *presentation.EntitySpatialEntry) (bool, error) {
		b, ok := entry.Model().(*entityBinding)
		if !ok || b.Kind != kind {
			return false, nil
		}
		if b.Removed || b.sdk == 0 || b.unitSpatial != entry || b.unitSpatialOwner != owner || b.unitSpatialHost != h || h.entities.byHolder[h.entities.bySDK[b.sdk]] != b {
			return false, errors.New("spatial entry lost its SDK binding")
		}
		return eligible(b)
	}, &a.scratch)
	if err != nil {
		return nil, err
	}
	best, err := presentation.NearestSpatial(a.scratch, focus)
	if err != nil || best == nil {
		return nil, err
	}
	return best.Model().(*entityBinding), nil
}

func (a *WorldAmbience) goodyLayer(h *services, p gamecore.Provider, owner *presentation.EntitySpatialOwner, v ambientScene) (audio.DirectLayer, error) {
	var layer audio.DirectLayer
	radius := 3 * v.PlotSize
	b, err := a.nearestEntity(h, owner, PlotParentEntity, v.Focus, radius, func(b *entityBinding) (bool, error) {
		var visible C.int
		var f C.x5_failure
		if C.x5_ambient_goody(p.Handle, p.Base, C.uintptr_t(b.sdk), &visible, &f) == 0 {
			return false, errors.New(C.GoString(&f.text[0]))
		}
		return visible != 0, Check(p)
	})
	if err != nil || b == nil {
		return layer, err
	}
	root, err := b.plotEntityRoot()
	if err != nil {
		return layer, err
	}
	tree, id, err := root.Resolve()
	if err != nil {
		return layer, err
	}
	t, err := tree.Local(id)
	if err != nil {
		return layer, err
	}
	ratio, err := presentation.SoundRatio(t.Translation, v.Focus, radius)
	if err != nil {
		return layer, err
	}
	return audio.DirectLayer{Hit: true, Play: a.goody, Gain: (1 - ratio) * v.Levels.Goody}, nil
}
