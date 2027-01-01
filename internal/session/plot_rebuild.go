//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "plot_builder.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
)

const plotCommonRebuilding plotRebuildPhase = plotRegionQuerying + 1

type plotRebuildBorrow struct {
	validate             func() error
	registry             *entityRegistry
	binding, ground      *entityBinding
	body                 *terrain.PlotBody
	current              *terrain.PlotCurrentBuilder
	holder, groundHolder unsafe.Pointer
	sdk                  uintptr
	serial               uint64
}

func borrowPlotRebuild(r *entityRegistry, b *entityBinding) plotRebuildBorrow {
	o := plotRebuildBorrow{registry: r, binding: b}
	if r != nil && b != nil {
		o.body, o.current, o.sdk, o.serial = b.PlotBody, b.plotCurrent, b.sdk, b.Serial
		o.holder, o.groundHolder = r.plotHolders[b.Serial], b.ground
		o.ground = r.byHolder[b.ground]
	}
	return o
}

func (o plotRebuildBorrow) check() error {
	b, r := o.binding, o.registry
	if b != nil && b.plotFailure != nil {
		return b.plotFailure
	}
	if r == nil || b == nil || o.body == nil || o.current == nil || o.ground == nil ||
		b.Removed || b.Kind != PlotParentEntity || b.Serial != o.serial || o.serial == 0 ||
		b.PlotBody != o.body || o.body.Serial != o.serial || b.plotCurrent != o.current ||
		o.holder == nil || r.plotHolders[o.serial] != o.holder || r.byHolder[o.holder] != b ||
		o.sdk == 0 || b.sdk != o.sdk || r.bySDK[o.sdk] != o.holder ||
		b.ground != o.groundHolder || r.byHolder[o.groundHolder] != o.ground ||
		o.ground.Removed || o.ground.Kind != PlotGroundEntity || o.ground.parent != o.holder ||
		o.ground.plotCurrent != o.current || o.body.Ground != o.ground.Serial {
		return errors.New("Plot rebuild lost its exact Parent/Ground BODY owner")
	}
	if o.validate != nil {
		if err := o.validate(); err != nil {
			return err
		}
	}
	if b.plotRebuild == plotCommonRebuilding && (o.body.Preparing != nil || o.body.RegionRequest != nil || b.plotReply != nil) {
		return errors.New("Plot common prefix acquired a foreign placement continuation")
	}
	return nil
}

func (o plotRebuildBorrow) call(before, after plotRebuildPhase, leaf func() error) (err error) {
	defer func() {
		if o.binding != nil {
			if o.binding.plotFailure != nil {
				err = o.binding.plotFailure
			} else if err != nil {
				o.binding.plotFailure = err
			}
		}
	}()
	if err := o.check(); err != nil {
		return err
	}
	if o.binding.plotRebuild != before {
		return errors.New("Plot rebuild lost its entered phase")
	}
	if leaf == nil {
		return errors.New("Plot rebuild has no actual reached receiver")
	}
	if err = leaf(); err != nil {
		return err
	}
	if err = o.check(); err != nil {
		return err
	}
	if o.binding.plotRebuild != after {
		return errors.New("Plot rebuild receiver changed its entered phase")
	}
	return nil
}

type plotRebuildCalls struct {
	captureTextureQueue func() (func(int, int) error, error)
	position            func() (int, int, error)
	minimap             func(int, int) error
	clearMetadata       func(terrain.PlotEntityPart) error
	refreshAux          func(terrain.PlotEntityPart) error
	retire              func() error
	reset               func() error
	refreshVisible      func() (bool, error)
	materializeEmpty    func() error
	completeLayout      func() error
	parentPose          func() error
}

func (o plotRebuildBorrow) rebuild(c plotRebuildCalls) (err error) {
	b := o.binding
	defer func() {
		if b != nil {
			if b.plotFailure != nil {
				err = b.plotFailure
			} else if err != nil {
				b.plotFailure = err
			}
		}
	}()
	if err := o.check(); err != nil {
		return err
	}
	if err := b.requirePlotContinuation(); err != nil {
		return err
	}
	if b.plotRebuild != plotIdle || o.body.Preparing != nil || o.body.RegionRequest != nil || b.plotReply != nil {
		return errors.New("Plot common rebuild overlaps an unfinished placement")
	}
	b.plotRebuild = plotCommonRebuilding
	b.unitFields.Flags |= 4
	o.body.ParentFlags = b.unitFields.Flags
	call := func(leaf func() error) error {
		published, generation := o.body.Published, o.body.Generation
		return o.call(plotCommonRebuilding, plotCommonRebuilding, func() error {
			if leaf == nil {
				return errors.New("Plot rebuild has no actual reached receiver")
			}
			if err := leaf(); err != nil {
				return err
			}
			if o.body.Published != published || o.body.Generation != generation {
				return errors.New("Plot common prefix changed its borrowed publication")
			}
			return nil
		})
	}
	var appendTexture func(int, int) error
	if err := call(func() error {
		if c.captureTextureQueue == nil {
			return errors.New("Plot rebuild has no Engine+98 capture")
		}
		var err error
		appendTexture, err = c.captureTextureQueue()
		return err
	}); err != nil {
		return err
	}
	position := func() (x, y int, err error) {
		err = call(func() error {
			if c.position == nil {
				return errors.New("Plot rebuild has no fresh SDK Y/X receiver")
			}
			x, y, err = c.position()
			return err
		})
		return
	}
	x, y, err := position()
	if err != nil {
		return err
	}
	if err := call(func() error {
		if appendTexture == nil {
			return errors.New("Plot rebuild has no captured Globe append receiver")
		}
		return appendTexture(x, y)
	}); err != nil {
		return err
	}
	x, y, err = position()
	if err != nil {
		return err
	}
	if err := call(func() error {
		if c.minimap == nil {
			return errors.New("Plot rebuild has no minimap receiver")
		}
		return c.minimap(x, y)
	}); err != nil {
		return err
	}
	for _, part := range [...]terrain.PlotEntityPart{terrain.PlotParentEntityBody, terrain.PlotGroundEntityBody} {
		if err := call(func() error {
			if c.clearMetadata == nil {
				return errors.New("Plot rebuild has no metadata clear receiver")
			}
			return c.clearMetadata(part)
		}); err != nil {
			return err
		}
		if err := call(func() error {
			if c.refreshAux == nil {
				return errors.New("Plot rebuild has no Engine+A4 receiver")
			}
			return c.refreshAux(part)
		}); err != nil {
			return err
		}
	}

	published, generation := o.body.Published, o.body.Generation
	if err := o.call(plotCommonRebuilding, plotCommonRebuilding, c.retire); err != nil {
		return err
	}
	expectedGeneration := generation
	if published != nil {
		expectedGeneration++
	}
	if o.body.Published != nil || o.body.Generation != expectedGeneration {
		return errors.New("Plot reset did not retire exactly its borrowed publication")
	}
	if err := call(c.reset); err != nil {
		return err
	}
	b.plotBatches, b.plotReply = nil, nil
	o.body.Departure, o.body.Preparing, o.body.RegionRequest = nil, nil, nil
	var visible bool
	if err := call(func() error {
		if c.refreshVisible == nil {
			return errors.New("Plot reset has no single visible-state continuation")
		}
		var err error
		visible, err = c.refreshVisible()
		return err
	}); err != nil {
		return err
	}
	if !visible {

		if published != nil {
			if err := o.registry.withdrawPlotPlacement(o.body); err != nil {
				return err
			}
		}
		b.plotRebuild = plotBuildingLayout
		generation := o.body.Generation
		if err := o.call(plotBuildingLayout, plotBuildingLayout, c.materializeEmpty); err != nil {
			return err
		}
		if o.body.Published != nil || o.body.Generation != generation || o.body.Preparing != nil || o.body.RegionRequest != nil || b.plotReply != nil {
			return errors.New("Plot empty materialization changed its reset publication state")
		}
		b.plotRebuild = plotIdle
		return nil
	}
	if err := o.call(plotCommonRebuilding, plotIdle, c.completeLayout); err != nil {
		return err
	}
	if o.body.Published == nil || o.body.Published.Current == nil || o.body.Preparing != nil ||
		o.body.RegionRequest != nil || b.plotReply != nil {
		return errors.New("Plot true rebuild did not finish its actual publication")
	}
	return o.call(plotIdle, plotIdle, c.parentPose)
}

func (h *services) borrowSourcePlotRebuild(p gamecore.Provider, b *entityBinding) plotRebuildBorrow {
	o := borrowPlotRebuild(&h.entities, b)
	o.validate = func() error {
		parent, err := h.sourcePlotEntity(p, b)
		if err != nil {
			return err
		}
		if parent != b {
			return errors.New("Plot rebuild borrowed Ground instead of its actual Parent")
		}
		return h.requirePlotExecutionPhase(b)
	}
	return o
}

func (h *services) rebuildPlotCurrent(p gamecore.Provider, b *entityBinding) error {
	o := h.borrowSourcePlotRebuild(p, b)
	if err := o.check(); err != nil {
		return err
	}
	position := func() (int, int, error) { return h.plotRebuildPosition(p, o) }
	return o.rebuild(plotRebuildCalls{
		captureTextureQueue: func() (func(int, int) error, error) { return h.capturePlotTextureQueue(p, b) },
		position:            position,
		minimap:             h.noteMinimapPlot,
		clearMetadata:       func(part terrain.PlotEntityPart) error { return o.current.ClearEntityMetadata(part) },
		refreshAux: func(part terrain.PlotEntityPart) error {
			if h.render.modelAux == nil {
				return errors.New("Plot rebuild has no actual Engine+A4")
			}
			model := b
			if part == terrain.PlotGroundEntityBody {
				model = o.ground
			}
			return h.render.modelAux.refresh(model)
		},
		retire: func() error {
			if o.body.Published != nil && h.entities.beforePlotRetire == nil {
				return errors.New("Plot SOURCE reset has no actual publication retirement receiver")
			}
			return h.entities.retirePlotPublication(b)
		},
		reset:            func() error { return o.current.Reset(b.plotBatches) },
		refreshVisible:   func() (bool, error) { return h.refreshPlotVisibleState(p, b) },
		materializeEmpty: func() error { return h.materializeEmptyPlotReset(p, b) },
		completeLayout:   func() error { return h.completePlotRebuild(p, o, position) },
		parentPose:       func() error { return h.posePlotParentWithRenderer(p, b) },
	})
}

func (h *services) plotRebuildPosition(p gamecore.Provider, o plotRebuildBorrow) (int, int, error) {
	if err := o.check(); err != nil {
		return 0, 0, err
	}
	if err := h.requirePlotVisibleOwner(p, o.binding); err != nil {
		return 0, 0, err
	}
	var x, y C.int
	var fail C.x5_failure
	if C.x5_plot_tree_position_v1(p.Handle, p.Base, C.uintptr_t(o.sdk), &x, &y, &fail) == 0 {
		return 0, 0, errors.New(C.GoString(&fail.text[0]))
	}
	if err := h.requirePlotVisibleOwner(p, o.binding); err != nil {
		return 0, 0, err
	}
	if err := o.check(); err != nil {
		return 0, 0, err
	}
	return int(x), int(y), nil
}

func (h *services) completePlotRebuild(p gamecore.Provider, o plotRebuildBorrow, position func() (int, int, error)) error {
	b, body := o.binding, o.body
	call := func(f func() error) error { return o.call(plotCommonRebuilding, plotCommonRebuilding, f) }
	if err := call(func() error { return b.choosePlotRandomWord(h.plotGraphicsProcess, &h.graphicsCRT, position) }); err != nil {
		return err
	}
	state := b.plotVisible
	v := terrain.PlotLayout{Bonus: int(state.bonus), Improvement: int(state.improvement),
		BonusImproved: bool(state.bonus_improved), BonusWorked: bool(state.bonus_worked), ImprovementWorked: bool(state.improvement_worked)}
	if err := call(func() error {
		if err := h.requirePlotVisibleOwner(p, b); err != nil {
			return err
		}
		var bonus, improvement *C.char
		var fail C.x5_failure
		if C.x5_plot_type_names_v1(p.Handle, p.Base, C.int(v.Bonus), C.int(v.Improvement), &bonus, &improvement, &fail) == 0 {
			return errors.New(C.GoString(&fail.text[0]))
		}
		if err := h.requirePlotVisibleOwner(p, b); err != nil {
			return err
		}
		var err error
		v.BonusType, err = h.codePage.Decode([]byte(C.GoString(bonus)))
		if err != nil {
			return err
		}
		v.ImprovementType, err = h.codePage.Decode([]byte(C.GoString(improvement)))
		return err
	}); err != nil {
		return err
	}
	if h.entities.plotDefinition == nil {
		return errors.New("Plot true rebuild has no actual L-system definition")
	}
	facts := plotFacts(p, C.uintptr_t(o.sdk), v)
	checkedInt := func(f func() (int, error)) func() (int, error) {
		return func() (value int, err error) { err = call(func() error { value, err = f(); return err }); return }
	}
	facts.Era, facts.Style = checkedInt(facts.Era), checkedInt(facts.Style)
	irrigated := facts.Irrigated
	facts.Irrigated = func() (value bool, err error) {
		err = call(func() error { value, err = irrigated(); return err })
		return
	}
	if err := call(func() error {
		var err error
		v.Goals, err = h.entities.plotDefinition.SelectPlotGoals(v.BonusType, v.ImprovementType, facts)
		return err
	}); err != nil {
		return err
	}
	q := &terrain.PlotRegionRequest{Serial: b.Serial, Local: true, Seed: b.plotRandomWord}
	if len(v.Goals.Required) != 0 {
		fact := func(field C.int, index int32) (value int32, err error) {
			err = call(func() error {
				if err := h.requirePlotVisibleOwner(p, b); err != nil {
					return err
				}
				var result C.int
				var fail C.x5_failure
				if C.x5_plot_fact_v1(p.Handle, p.Base, C.uintptr_t(o.sdk), field, C.int(index), &result, &fail) == 0 {
					return errors.New(C.GoString(&fail.text[0]))
				}
				value = int32(result)
				return h.requirePlotVisibleOwner(p, b)
			})
			return
		}
		if err := call(func() error {
			var err error
			v.CropArea, err = h.entities.plotDefinition.PlotCropArea(v.Goals.Required, func() (int32, error) { return fact(C.X5_PB_YIELD_COUNT, 0) }, func(i int32) (int32, error) { return fact(C.X5_PB_YIELD, i) })
			return err
		}); err != nil {
			return err
		}
		city, err := fact(C.X5_PB_CITY, 0)
		if err != nil {
			return err
		}
		q.Local = false
		q.Point = [2]float32{body.Point[0], body.Point[1]}
		q.Radius = body.PlotSize * math.Float32frombits(0x3f87c3b2)
		q.City = city != 0
	}
	if err := o.check(); err != nil {
		return err
	}
	if b.plotRebuild != plotCommonRebuilding {
		return errors.New("Plot layout lost its common continuation before FIFO append")
	}
	body.Layout = v
	body.Preparing, body.RegionRequest = &v, q
	h.entities.plotQueue = append(h.entities.plotQueue, q)
	b.plotRebuild = plotPlacementPending
	if !q.Local {
		body.Deferred = "required L-system goal needs placement"
	}
	if err := h.finishPlotRegion(p, q); err != nil {
		return fmt.Errorf("Plot (%d,%d) common layout: %w", b.X, b.Y, err)
	}
	return nil
}

type plotFreezeCalls struct {
	option       func() (bool, error)
	selectSource func(bool) error
	apply        func(bool) error
}

func (o plotRebuildBorrow) freeze(c plotFreezeCalls) (err error) {
	b := o.binding
	defer func() {
		if b != nil {
			if b.plotFailure != nil {
				err = b.plotFailure
			} else if err != nil {
				b.plotFailure = err
			}
		}
	}()
	if err := o.check(); err != nil {
		return err
	}
	if err := b.requirePlotContinuation(); err != nil {
		return err
	}
	if b.plotRebuild != plotIdle {
		return errors.New("Plot freeze overlaps an unfinished rebuild")
	}
	b.plotRebuild = plotCommonRebuilding
	call := func(f func() error) error { return o.call(plotCommonRebuilding, plotCommonRebuilding, f) }
	read := func() (value bool, err error) {
		err = call(func() error {
			if c.option == nil {
				return errors.New("Plot freeze has no actual Option5 receiver")
			}
			value, err = c.option()
			return err
		})
		return
	}
	compared, err := read()
	if err != nil {
		return err
	}
	if (b.unitFields.Flags&(1<<13) != 0) == compared {
		b.plotRebuild = plotIdle
		return nil
	}
	selected, err := read()
	if err != nil {
		return err
	}

	b.unitFields.Flags &^= 1 << 13
	if selected {
		b.unitFields.Flags |= 1 << 13
	}
	o.body.ParentFlags = b.unitFields.Flags
	o.body.Frozen = selected
	if err := call(func() error {
		if c.selectSource == nil {
			return errors.New("Plot freeze has no live SOURCE selection")
		}
		return c.selectSource(selected)
	}); err != nil {
		return err
	}
	if err := call(func() error {
		if c.apply == nil {
			return errors.New("Plot freeze has no acknowledged Window receiver")
		}
		return c.apply(selected)
	}); err != nil {
		return err
	}
	b.plotRebuild = plotIdle
	return nil
}

func (h *services) freezePlotCurrent(p gamecore.Provider, b *entityBinding) error {
	o := h.borrowSourcePlotRebuild(p, b)
	return o.freeze(plotFreezeCalls{
		option:       func() (bool, error) { return ClientOption(p, true, 5) },
		selectSource: o.current.SelectFrozen,
		apply:        func(frozen bool) error { return h.applyPlotFreeze(p, b, frozen) },
	})
}
