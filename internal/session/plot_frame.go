//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "plot_art.h"
#include "plot_builder.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
	"errors"
	"fmt"
	"math"
	"slices"
)

type plotRebuildPhase uint8

const (
	plotIdle plotRebuildPhase = iota
	plotWaitingForActors
	plotBuildingLayout
	plotPlacementPending
	plotPlacementCompleting
	plotRegionQuerying
)

func (h *services) plotDepartureAction(path string) (*nap.PlotAction, error) {
	if h.entities.plotDepartures == nil {
		h.entities.plotDepartures = make(map[string]*nap.PlotAction)
	}
	if action := h.entities.plotDepartures[path]; action != nil {
		return action, nil
	}
	action, e := nap.LoadPlotAction(h.catalog, path, 4)
	if e == nil {
		h.entities.plotDepartures[path] = action
	}
	return action, e
}

func (h *services) departingActors(previous *terrain.PlotLayout, frameTime float64) (*terrain.PlotDeparture, error) {
	if previous == nil || previous.Improvement < 0 {
		return nil, nil
	}
	var departure *terrain.PlotDeparture
	for _, asset := range append(slices.Clone(previous.Placed), previous.Fallback...) {
		if asset.KFM == "" {
			continue
		}
		action, err := h.plotDepartureAction(asset.KFM)
		if err != nil {
			return nil, err
		}
		seq := action.Sequence
		if seq == nil {
			continue
		}
		duration := float32((float64(seq.Stop) - float64(seq.Start)) / float64(seq.Frequency))
		if duration < 0 || math.IsNaN(float64(duration)) || math.IsInf(float64(duration), 0) || seq.Frequency <= 0 {
			return nil, fmt.Errorf("invalid outgoing plot sequence timing in %s", asset.KFM)
		}
		if departure == nil {
			departure = &terrain.PlotDeparture{Start: frameTime, Actions: make(map[string]*nap.PlotAction)}
		}
		departure.Actions[asset.KFM], departure.Duration = action, duration
	}
	return departure, nil
}

func AdvancePlotGraphics(p gamecore.Provider, frameTime float64) (bool, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return false, e
	}
	if h.render.plotPoseDomain == terrain.PlotPoseSource {
		return false, errors.New("SOURCE Plot graphics advances only through construction or the common Engine frame")
	}
	if err := h.entities.requirePlotContinuations(); err != nil {
		return false, err
	}
	if !h.plots.live {
		return false, nil
	}
	if err := h.updateWallArchive(false); err != nil {
		return false, err
	}

	observed, e := h.plotBodies(p, true)
	if e != nil {
		return false, e
	}
	changed := false
	for _, src := range observed {
		ptr := h.entities.plotHolders[src.Serial]
		b := h.entities.byHolder[ptr]
		if b == nil {
			return false, errors.New("expired layout publisher")
		}
		if err := b.requirePlotContinuation(); err != nil {
			return changed, err
		}
		dirty := src.Layout.Dirty || src.Layout.StateDifferent
		if (b.plotRebuild == plotBuildingLayout || b.plotRebuild == plotPlacementPending) && dirty {

			b.plotRebuild = plotIdle
		}
		var f C.x5_failure
		if b.plotRebuild == plotIdle {
			if !dirty {
				continue
			}
			var revealed C.int
			if C.x5_plot_revealed_v1(p.Handle, p.Base, C.uintptr_t(b.sdk), &revealed, &f) == 0 {
				return false, errors.New(C.GoString(&f.text[0]))
			}
			if revealed == 0 {
				continue
			}
			b.PlotBody.Departure, e = h.departingActors(b.PlotBody.Published, frameTime)
			if e != nil {
				return false, e
			}
			if b.PlotBody.Departure != nil {
				changed = true
			}
			b.plotRebuild = plotWaitingForActors
		}
		if b.plotRebuild == plotWaitingForActors {

			if C.x5_plot_consume_dirty_v1(p.Handle, p.Base, C.uintptr_t(b.sdk), &f) == 0 {
				return false, errors.New(C.GoString(&f.text[0]))
			}
			if e = Check(p); e != nil {
				return false, e
			}
			if transition := b.PlotBody.Departure; transition != nil && frameTime-transition.Start <= float64(transition.Duration) {
				continue
			}
			if e := h.noteMinimapPlot(src.At.X, src.At.Y); e != nil {
				return false, e
			}

			if err := h.entities.retirePlotPublication(b); err != nil {
				return false, err
			}
			if b.plotCurrent != nil {
				if err := b.plotCurrent.Reset(b.plotBatches); err != nil {
					return false, err
				}
			} else if b.plotBatches != nil {
				return false, errors.New("Plot batch context has no physical BODY owner")
			}
			b.plotBatches = nil
			b.plotReply = nil
			b.PlotBody.Departure = nil
			b.PlotBody.Preparing = nil
			b.PlotBody.RegionRequest = nil
			b.plotRebuild = plotBuildingLayout
		}

		if b.plotRebuild != plotBuildingLayout {
			continue
		}
		seed := src.BeginLayoutRandom(&h.graphicsCRT)
		if len(src.Layout.Goals.Required) != 0 {
			fact := func(field C.int, index int32) (int32, error) {
				var v C.int
				if C.x5_plot_fact_v1(p.Handle, p.Base, C.uintptr_t(b.sdk), field, C.int(index), &v, &f) == 0 {
					return 0, errors.New(C.GoString(&f.text[0]))
				}
				return int32(v), nil
			}
			v := src.Layout.Clone()
			v.CropArea, e = h.entities.plotDefinition.PlotCropArea(v.Goals.Required,
				func() (int32, error) { return fact(C.X5_PB_YIELD_COUNT, 0) },
				func(i int32) (int32, error) { return fact(C.X5_PB_YIELD, i) })
			if e != nil {
				return false, e
			}
			city, e := fact(C.X5_PB_CITY, 0)
			if e != nil {
				return false, e
			}
			b.PlotBody.RegionRequest = &terrain.PlotRegionRequest{Serial: b.Serial, Point: [2]float32{src.Point[0], src.Point[1]}, Radius: src.PlotSize * math.Float32frombits(0x3f87c3b2), City: city != 0, Seed: seed}
			h.entities.plotQueue = append(h.entities.plotQueue, b.PlotBody.RegionRequest)
			b.PlotBody.Preparing = &v
			b.plotRebuild = plotPlacementPending
			changed = true
			b.PlotBody.Deferred = "required L-system goal needs placement"
			continue
		}
		v := src.Layout.Clone()
		q := &terrain.PlotRegionRequest{Serial: b.Serial, Local: true}
		b.PlotBody.Preparing, b.PlotBody.RegionRequest = &v, q
		b.plotRebuild = plotPlacementPending
		h.entities.plotQueue = append(h.entities.plotQueue, q)
		changed = true
	}
	applied, e := h.finishPlotQueue(p)
	changed = changed || applied
	if changed {
		h.entities.visualRevision++
	}
	return changed, e
}
