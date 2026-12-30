//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"sort"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
)

type plotConstructionScope struct {
	epoch                     uint32
	binding                   *plotPublicationBinding
	current                   *entityBinding
	active, completed, closed bool
	failure                   error
}

func (s *plotConstructionScope) fail(err error) error {
	if s.failure == nil && err != nil {
		s.failure = err
	}
	return s.failure
}

func (s *plotConstructionScope) check(h *services, b *entityBinding) error {
	if s == nil {
		return errors.New("Plot construction has no actual scope")
	}
	if s.failure != nil {
		return s.failure
	}
	if h == nil || h.render.plotConstruction != s || !s.active || s.completed || s.closed ||
		!h.render.live || h.render.epoch != s.epoch || s.epoch == 0 ||
		h.render.plotPoseDomain != terrain.PlotPoseSource || s.binding == nil ||
		h.render.plotBinding != s.binding || s.binding.epoch != s.epoch ||
		h.render.plotRegion == nil || h.render.plotPose == nil || h.render.plotMaterialize == nil ||
		h.render.plotRetirement == nil || h.unitFrame.activeFrame != nil ||
		h.unitFrame.incarnation == s.epoch && h.unitFrame.ordinal != 0 ||
		b != nil && s.current != b {
		return errors.New("Plot construction lost its exact pre-frame WORLD scope")
	}
	if b != nil && b.plotFailure != nil {
		return b.plotFailure
	}
	return nil
}

func (h *services) requirePlotConstructionComplete() error {
	if h == nil || h.render.plotConstruction == nil {
		return errors.New("Plot TIME requires completed cold construction")
	}
	s := h.render.plotConstruction
	if s.failure != nil {
		return s.failure
	}
	if !s.completed || s.active || s.closed || !h.render.live || s.epoch == 0 ||
		h.render.epoch != s.epoch || h.render.plotPoseDomain != terrain.PlotPoseSource ||
		s.binding == nil || h.render.plotBinding != s.binding || s.binding.epoch != s.epoch {
		return errors.New("Plot construction is not complete in this WORLD")
	}
	return nil
}

func (h *services) requirePlotExecutionPhase(b *entityBinding) error {
	if h != nil && h.render.plotConstruction != nil && h.render.plotConstruction.active {
		return h.render.plotConstruction.check(h, b)
	}
	if err := h.requirePlotConstructionComplete(); err != nil {
		return err
	}
	frame := h.unitFrame.activeFrame
	if frame == nil || frame.Incarnation != h.render.epoch || frame.Ordinal == 0 {
		return errors.New("Plot rebuild requires its actual Engine frame or cold construction")
	}
	return nil
}

func InitializePlotGraphics(p gamecore.Provider) (err error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if prior := h.render.plotConstruction; prior != nil {
		return prior.fail(errors.New("Plot cold construction cannot be entered twice"))
	}
	s := &plotConstructionScope{epoch: h.render.epoch, binding: h.render.plotBinding, active: true}
	h.render.plotConstruction = s
	defer func() {
		if err != nil {
			s.fail(err)
		}
		s.active = false
		if s.failure != nil {
			err = s.failure
			return
		}
		s.current = nil
		s.completed = true
	}()
	if err = s.check(h, nil); err != nil {
		return err
	}
	if !h.plots.live {
		return errors.New("Plot construction has no graphical WORLD")
	}
	if err = h.entities.requirePlotContinuations(); err != nil {
		return err
	}
	if len(h.entities.plotQueue) != 0 {
		return errors.New("Plot construction found an earlier placement FIFO")
	}
	if err = h.updateWallArchive(false); err != nil {
		return err
	}
	if err = s.check(h, nil); err != nil {
		return err
	}

	var parents []*entityBinding
	for serial, holder := range h.entities.plotHolders {
		b := h.entities.byHolder[holder]
		if b == nil || b.Serial != serial || b.PlotBody == nil {
			return errors.New("Plot construction found an expired Parent binding")
		}
		if !b.Removed {
			parents = append(parents, b)
		}
	}
	sort.Slice(parents, func(i, j int) bool { return parents[i].Serial < parents[j].Serial })
	checkCensus := func() error {
		if err := s.check(h, nil); err != nil {
			return err
		}
		live := 0
		for serial, holder := range h.entities.plotHolders {
			b := h.entities.byHolder[holder]
			if b == nil || b.Serial != serial {
				return errors.New("Plot construction lost its live census")
			}
			if !b.Removed {
				live++
			}
		}
		if live != len(parents) {
			return errors.New("Plot construction changed its Parent census")
		}
		for _, b := range parents {
			if b.Removed || h.entities.byHolder[h.entities.plotHolders[b.Serial]] != b {
				return errors.New("Plot construction replaced a retained Parent")
			}
		}
		return nil
	}
	for _, b := range parents {
		if err = s.check(h, nil); err != nil {
			return err
		}
		s.current = b
		o := h.borrowSourcePlotRebuild(p, b)
		if err = o.check(); err != nil {
			return err
		}
		if b.plotRebuild != plotIdle || b.plotPending || b.plotApplyPending ||
			b.PlotBody.Generation != 0 || b.PlotBody.Published != nil ||
			b.PlotBody.Preparing != nil || b.PlotBody.RegionRequest != nil || b.plotReply != nil {
			return errors.New("Plot construction found an already entered layout")
		}
		required, e := h.plotLayoutRequired(p, b)
		if e != nil {
			return e
		}
		if err = o.check(); err != nil {
			return err
		}
		if !required {
			continue
		}

		if err = h.plotTimeOperations(p, b, nil, nil).consumeDirty(); err != nil {
			return err
		}
		if err = o.check(); err != nil {
			return err
		}
		if err = h.rebuildPlotCurrent(p, b); err != nil {
			return err
		}
		if err = o.check(); err != nil {
			return err
		}
		if b.plotRebuild != plotIdle || len(h.entities.plotQueue) != 0 {
			return errors.New("Plot construction returned before its physical completion")
		}
	}
	s.current = nil
	if err := checkCensus(); err != nil {
		return err
	}
	h.prepareRouteModels(p)
	return nil
}
