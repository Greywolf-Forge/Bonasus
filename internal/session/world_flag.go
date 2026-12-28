//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdlib.h>
#include "world_flag.h"
#include "plot_scene.h"
*/
import "C"

import (
	"errors"
	"math"
	"slices"
	"sort"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

type worldFlagRecord struct {
	state          presentation.WorldFlag
	plot           unsafe.Pointer
	pooled, hidden bool
	activeIndex    int
	host           *services
	holder         unsafe.Pointer
	current        *presentation.WorldFlagCurrentOwner
	spatial        *presentation.EntitySpatialEntry
	spatialOwner   *presentation.EntitySpatialOwner
	incarnation    uint32
	failure        error
	retiring       bool
}

func flagRecord(h *services, ptr unsafe.Pointer) *worldFlagRecord {
	v := h.plots.handles[ptr]
	if v == nil || v.flag == nil || v.flag.pooled {
		h.fail(errors.New("world flag callback outside active SDK plot ownership"))
		return nil
	}
	return v.flag
}

func (f *worldFlagRecord) appearance(p gamecore.Provider, player int32, fresh bool) (bool, error) {
	v, err := captureFlag(p, player, false)
	if err != nil {
		return false, err
	}
	changed := fresh || v.ArtType != f.state.Appearance.ArtType
	if changed {
		main, err := MiscEffect(p, v.ArtType)
		if err != nil {
			return false, err
		}
		coin, err := MiscEffect(p, "ART_UNITGROUP_COIN")
		if err != nil {
			return false, err
		}
		glow, err := MiscEffect(p, "ART_UNITGROUP_FLAG_GLOW")
		if err != nil {
			return false, err
		}
		f.state.PlotSize, f.state.Scale = main.PlotSize, float32(math.Abs(float64(main.Scale)))
		f.state.CoinKFM, f.state.CoinScale = coin.KFM, float32(math.Abs(float64(coin.Scale)))
		f.state.GlowNIF, f.state.GlowScale = glow.NIF, float32(math.Abs(float64(glow.Scale)))
		f.hidden = false
	}
	f.state.Appearance = v
	return changed, nil
}

func (f *worldFlagRecord) position(h *services, p gamecore.Provider, plot unsafe.Pointer, offset bool) (err error) {
	if err = f.check(); err != nil {
		return err
	}
	defer func() { err = f.failed("flag: set position", err) }()
	if plot == nil {
		return errors.New("world flag position needs an SDK plot")
	}
	if f.plot == plot {
		return nil
	}
	var v C.x5_flag_position
	var d C.x5_failure
	if C.x5_get_flag_position(p.Handle, p.Base, plot, truth(offset), &v, &d) == 0 {
		return errors.New(C.GoString(&d.text[0]))
	}
	coord := func(point, frac C.float) float32 {
		shift := float32(float32(float32(v.size)*float32(frac)) * .5)
		return float32(float32(point) + shift)
	}
	point := [3]float32{coord(v.point_x, v.dx), coord(v.point_y, v.dy), 0}
	z, err := h.landscape.HeightAt(point, true)
	if err != nil {
		return err
	}
	point[2] = z
	f.plot = plot
	f.state.PlotX, f.state.PlotY = int(v.x), int(v.y)
	f.state.Point = point
	changed, err := f.current.Position(point)
	if err != nil || !changed {
		return err
	}
	if f.current.Fields().Descriptor != nil {
		if err = relocateEntitySpatial(h, f.spatialOwner, f.spatial, f.current.Fields(), point); err != nil {
			return err
		}
	}
	return nil
}

func (f *worldFlagRecord) units(p gamecore.Provider, plot unsafe.Pointer, offset bool) (err error) {
	if err = f.check(); err != nil {
		return err
	}
	defer func() { err = f.failed("flag: update units", err) }()
	if plot == nil || plot != f.plot {
		return errors.New("world flag update on a different SDK plot")
	}
	if err = f.current.BeginUnits(); err != nil {
		return err
	}
	var v C.x5_flag_order
	var d C.x5_failure
	var visible C.int
	if C.x5_flag_active_visible(p.Handle, p.Base, plot, 1, &visible, &d) == 0 {
		return errors.New(C.GoString(&d.text[0]))
	}
	if visible == 0 || offset {
		return f.setUnitState(p, false, f.state.Coins[:0], &v)
	}
	trained := f.host.engineSettings.Int("FlagLeaderBadge", 0) != 0
	if C.x5_get_flag_units(p.Handle, p.Base, plot, truth(trained), &v, &d) == 0 {
		return errors.New(C.GoString(&d.text[0]))
	}
	defer C.free(unsafe.Pointer(v.units))
	if err := Check(p); err != nil {
		return err
	}
	coins := f.state.Coins[:0]
	selected := false
	for i, r := range unsafe.Slice(v.units, int(v.count)) {
		selected = selected || r.selected != 0
		if i >= 8 {
			continue
		}
		seq, err := flagMedal(p, r.unit, v.team)
		if err != nil {
			return err
		}
		coins = append(coins, 10*i+seq)
	}
	return f.setUnitState(p, selected, coins, &v)
}

func (f *worldFlagRecord) setUnitState(p gamecore.Provider, selected bool, coins []int, order *C.x5_flag_order) error {
	if f.state.UnitRevision == math.MaxUint64 {
		return errors.New("world flag coin revision overflow")
	}
	f.state.Selected, f.state.Leader, f.state.Coins = selected, order.badge != 0, coins
	f.state.Badge, f.state.UnitCount = presentation.FlagBadge(order.badge), int(order.count)
	f.current.Selected(selected)
	q := flagStackSource{p, f.host}
	if err := f.current.UpdateStack(&f.host.engineSettings, q, f.state.UnitCount, int32(order.first_owner)); err != nil {
		return err
	}
	if err := f.current.FinishUnits(coins, f.state.Badge); err != nil {
		return err
	}
	f.state.UnitRevision++
	return nil
}

func flagMedal(p gamecore.Provider, unit unsafe.Pointer, activeTeam C.int) (int, error) {
	var d C.x5_failure
	get := func(field C.int) (C.int, error) {
		var value C.int
		if C.x5_flag_unit_get(p.Handle, p.Base, unit, field, &value, &d) == 0 {
			return 0, errors.New(C.GoString(&d.text[0]))
		}
		return value, Check(p)
	}
	team, err := get(C.X5_FLAG_UNIT_TEAM)
	if err != nil || team != activeTeam {
		return 13, err
	}
	waiting, err := get(C.X5_FLAG_UNIT_WAITING)
	if err != nil || waiting != 0 {
		return 13, err
	}
	moves, err := get(C.X5_FLAG_UNIT_CAN_MOVE)
	if err != nil || moves == 0 {
		return 12, err
	}
	moved, err := get(C.X5_FLAG_UNIT_MOVED)
	if moved != 0 {
		return 14, err
	}
	return 11, err
}

func (f *worldFlagRecord) reload(h *services, p gamecore.Provider, player int32, fresh bool) (err error) {
	if f.failure != nil {
		return f.failure
	}
	if !fresh {
		if err = f.check(); err != nil {
			return err
		}
	}
	trace := worldFlagTraceContext{freshKnown: true, fresh: fresh}
	f.traceSourceLifecycle("reload.begin", trace, nil)
	defer func() {
		err = f.failed("flag: rebuild appearance", err)
		f.traceSourceLifecycle("reload.end", trace, err)
	}()
	changed, err := f.appearance(p, player, fresh)
	trace.changedKnown, trace.changed = err == nil, changed
	if err != nil {
		return err
	}
	if f.current == nil {
		if !fresh || f.host != h || !h.render.live || !h.animationDefaultsKnown {
			return errors.New("WorldFlag constructor lacks its actual WORLD/animation-default owner")
		}
		f.current, err = presentation.NewWorldFlagCurrentOwner(h.graphicsAssets, &h.inlineTime, h.defaultAnimationPageMax)
		if err != nil {
			return err
		}
		f.incarnation = h.render.epoch
		f.current.Fields().Flags |= 1
	}
	if changed {
		if err = f.current.BeginRebuild(f.state); err != nil {
			return err
		}
	}

	f.traceSourceLifecycle("appearance.begin", trace, nil)
	if err = h.applyCurrentFlagAppearance(p, f); err != nil {
		return err
	}
	if changed && f.plot != nil {
		plot := f.plot
		var resident C.int
		var d C.x5_failure
		if C.x5_map_has_flag_plot(p.Handle, p.Base, plot, C.int(f.state.PlotX), C.int(f.state.PlotY), &resident, &d) == 0 {
			return errors.New(C.GoString(&d.text[0]))
		}
		if resident == 0 && !f.pooled {
			return errors.New("active flag lost the owning SDK map")
		}
		f.plot = nil

		if resident != 0 {
			if err = f.position(h, p, plot, false); err != nil {
				return err
			}
			if err = f.units(p, plot, false); err != nil {
				return err
			}
		}
	}
	if changed {
		if err = f.current.EndRebuild(); err != nil {
			return err
		}
	}
	if fresh {
		return f.initializeSpatial(p)
	}
	return nil
}

func (h *services) activateFlag(ptr unsafe.Pointer, f *worldFlagRecord) {
	f.pooled = false
	f.activeIndex = len(h.plots.activeFlags)
	h.plots.activeFlags = append(h.plots.activeFlags, ptr)
	h.entities.visualRevision++
	f.traceSourceLifecycle("activate", worldFlagTraceContext{}, nil)
}

//export x5_world_flag_create
func x5_world_flag_create(token C.uintptr_t, player C.int) unsafe.Pointer {
	h := entityHost(token)
	if h == nil {
		return nil
	}
	if !h.plots.live {
		h.fail(errors.New("world flag requested outside graphical world"))
		return nil
	}
	p := activeClient.Load().provider
	n := len(h.plots.flagPool)
	if n > 0 {
		ptr := h.plots.flagPool[n-1]
		f := h.plots.handles[ptr].flag
		h.plots.flagPool = h.plots.flagPool[:n-1]
		if err := f.reload(h, p, int32(player), false); err != nil {
			h.fail(err)
			return nil
		}
		if err := f.initializeSpatial(p); err != nil {
			h.fail(f.failed("flag: reuse spatial registration", err))
			return nil
		}
		h.activateFlag(ptr, f)
		return ptr
	}
	f := &worldFlagRecord{host: h}
	h.plots.pendingFlags = append(h.plots.pendingFlags, f)
	if err := f.reload(h, p, int32(player), true); err != nil {
		h.fail(err)
		return nil
	}
	ptr := x5_plot_create(token, C.X5_P_FLAG, player)
	if ptr == nil {
		return nil
	}
	h.plots.bindFlagHolder(ptr, f)
	h.plots.pendingFlags = slices.DeleteFunc(h.plots.pendingFlags, func(pending *worldFlagRecord) bool { return pending == f })
	h.activateFlag(ptr, f)
	return ptr
}

func (p *plotScene) bindFlagHolder(ptr unsafe.Pointer, f *worldFlagRecord) {
	v := p.handles[ptr]
	f.state.Serial, f.holder = v.Serial, ptr
	v.flag = f
	p.flagOrder = nil
}

//export x5_world_flag_drop
func x5_world_flag_drop(token C.uintptr_t, ptr unsafe.Pointer) {
	h := entityHost(token)
	if h == nil || ptr == nil {
		return
	}
	f := flagRecord(h, ptr)
	if f == nil {
		return
	}
	if err := f.check(); err != nil {
		h.fail(err)
		return
	}
	if err := h.unregisterWorldFlagSpatial(f); err != nil {
		h.fail(f.failed("flag: remove pooled flag from the scene", err))
		return
	}
	last := len(h.plots.activeFlags) - 1
	moved := h.plots.activeFlags[last]
	h.plots.activeFlags[f.activeIndex] = moved
	h.plots.handles[moved].flag.activeIndex = f.activeIndex
	h.plots.activeFlags[last] = nil
	h.plots.activeFlags = h.plots.activeFlags[:last]
	f.pooled = true
	h.plots.flagPool = append(h.plots.flagPool, ptr)
	h.entities.visualRevision++
	f.traceSourceLifecycle("pool", worldFlagTraceContext{}, nil)
}

//export x5_world_flag_player
func x5_world_flag_player(token C.uintptr_t, ptr unsafe.Pointer) C.int {
	if h := entityHost(token); h != nil {
		if f := flagRecord(h, ptr); f != nil {
			return C.int(f.state.Appearance.Player)
		}
	}
	return -1
}

//export x5_world_flag_plot
func x5_world_flag_plot(token C.uintptr_t, ptr unsafe.Pointer) unsafe.Pointer {
	if h := entityHost(token); h != nil {
		if f := flagRecord(h, ptr); f != nil {
			return f.plot
		}
	}
	return nil
}

//export x5_world_flag_change
func x5_world_flag_change(token C.uintptr_t, ptr unsafe.Pointer, op C.int, plot unsafe.Pointer, value C.int) {
	h := entityHost(token)
	if h == nil {
		return
	}
	f := flagRecord(h, ptr)
	if f == nil {
		return
	}
	p := activeClient.Load().provider
	var err error
	switch op {
	case C.X5_FLAG_POSITION:
		err = f.position(h, p, plot, value != 0)
	case C.X5_FLAG_UNITS:
		err = f.units(p, plot, value != 0)
	case C.X5_FLAG_ERA:
		err = f.reload(h, p, f.state.Appearance.Player, false)
	case C.X5_FLAG_VISIBLE:
		err = f.check()
		if err == nil {
			f.hidden = value == 0
			f.current.Fields().Visible(value != 0)
		}
	default:
		err = errors.New("unknown world flag operation")
	}
	if err != nil {
		h.fail(err)
		return
	}
	h.entities.visualRevision++
}

func WorldFlags(p gamecore.Provider) ([]presentation.WorldFlag, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if !h.plots.live || h.cityScreen || h.bareMapMode() {
		return nil, nil
	}
	rows := make([]C.x5_flag_visibility, 0, len(h.plots.activeFlags))
	for _, ptr := range h.plots.activeFlags {
		f := h.plots.handles[ptr].flag
		if !f.hidden && f.plot != nil {
			rows = append(rows, C.x5_flag_visibility{plot: f.plot, handle: ptr})
		}
	}
	if len(rows) == 0 {
		return nil, nil
	}
	var d C.x5_failure
	if C.x5_read_flag_visibility(p.Handle, p.Base, unsafe.SliceData(rows), C.size_t(len(rows)), &d) == 0 {
		return nil, errors.New(C.GoString(&d.text[0]))
	}
	count := 0
	for _, source := range rows {
		if source.visible != 0 && source.fighting == 0 {
			count++
		}
	}
	out := slices.Grow([]presentation.WorldFlag(nil), count)
	var selectionChecked, citySelected bool
	for _, source := range rows {
		if source.visible == 0 || source.fighting != 0 {
			continue
		}
		f := h.plots.handles[source.handle].flag
		row := f.state
		if row.Selected {
			if !selectionChecked {
				city, e := (citySelection{p: p, host: h}).head()
				if e != nil {
					return nil, e
				}
				citySelected = city.ptr != nil
				selectionChecked = true
			}
			row.SelectionGlow = !citySelected
		}
		row.Coins = slices.Clone(row.Coins)
		row.Visible = true
		out = append(out, row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Serial < out[j].Serial })
	return out, Check(p)
}
