//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"sync"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/session"
	"bonasusx5/internal/terrain"
	"bonasusx5/internal/window"
)

type worldPlotConstruction struct {
	mu                sync.Mutex
	epoch             uint32
	surface           *terrain.Surface
	land              *window.Land
	active, completed bool
	failure           error
}

func (s *worldPlotConstruction) retain(err error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure == nil && err != nil {
		s.failure = err
	}
	if s.failure != nil {
		return s.failure
	}
	return err
}

func (s *worldPlotConstruction) blocksDraw() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.active || s.failure != nil || !s.completed
}

func (b *worldLink) requirePlotConstruction(required bool) error {
	if b == nil {
		return errors.New("Plot construction has no WORLD link")
	}
	s := b.plotConstruction.Load()
	if s == nil {
		if required {
			return errors.New("Engine frames require completed Plot cold construction")
		}
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure != nil {
		return s.failure
	}
	if !s.completed || s.active || s.epoch == 0 {
		return errors.New("Plot cold construction has not completed")
	}
	if world := b.latest.Load(); world != nil && world.unitIncarnation != s.epoch {
		return errors.New("Plot construction belongs to another WORLD")
	}
	return nil
}

func (b *worldLink) requirePlotConstructionComplete() error {
	return b.requirePlotConstruction(b != nil && b.unitFrameReceiverLive.Load())
}

func (b *worldLink) initializePlotGraphics(p gamecore.Provider) (err error) {
	if b == nil {
		return errors.New("Plot construction has no WORLD link")
	}
	if prior := b.plotConstruction.Load(); prior != nil {
		return prior.retain(errors.New("Plot cold construction cannot be entered twice"))
	}
	epoch, err := session.UnitFrameIncarnation(p)
	if err != nil {
		return err
	}
	s := &worldPlotConstruction{epoch: epoch, surface: b.initialSurface, active: true}
	if !b.plotConstruction.CompareAndSwap(nil, s) {
		return b.plotConstruction.Load().retain(errors.New("Plot construction replaced its WORLD scope"))
	}
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.failure == nil && err != nil {
			s.failure = err
		}
		s.active = false
		if s.failure != nil {
			err = s.failure
			return
		}
		s.completed = true

		s.surface, s.land = nil, nil
	}()
	if _, _, err = b.borrowPlotConstruction(epoch); err != nil {
		return err
	}
	if err = session.InitializePlotGraphics(p); err != nil {
		return err
	}
	current, _, err := b.borrowPlotConstruction(epoch)
	if err != nil {
		return err
	}
	if current != s {
		return errors.New("Plot constructor lost its completed scope")
	}
	return nil
}

func (b *worldLink) borrowPlotConstruction(epoch uint32) (*worldPlotConstruction, *terrain.Surface, error) {
	if b == nil {
		return nil, nil, nil
	}
	s := b.plotConstruction.Load()
	if s == nil {
		return nil, nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure != nil {
		return nil, nil, s.failure
	}
	if !s.active {
		return nil, nil, nil
	}
	if s.completed || epoch == 0 || epoch != s.epoch || s.surface == nil ||
		b.plotConstruction.Load() != s || b.initialSurface != s.surface || b.latest.Load() != nil ||
		b.unitFrameRunning || b.unitFrameBegin != nil || b.unitFrameReceiverLive.Load() {
		s.failure = errors.New("Plot cold borrow lost its exact bootstrap Surface")
		return nil, nil, s.failure
	}
	return s, s.surface, nil
}

func (b *worldLink) checkPlotConstructionWindow(s *worldPlotConstruction, surface *terrain.Surface,
	pending *pendingSceneFrame, observed *worldObservation, land *window.Land) error {
	if b == nil || s == nil {
		return errors.New("Plot construction has no physical Window borrow")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure != nil {
		return s.failure
	}
	if b.rendererDrawingStopped || b.plotConstruction.Load() != s || !s.active || s.completed ||
		s.epoch == 0 || surface == nil || surface != s.surface || land == nil ||
		pending != nil || observed != nil || b.latest.Load() != nil || b.unitFrameReceiverLive.Load() {
		return errors.New("Plot construction differs from its active bootstrap Land")
	}
	if s.land == nil {
		s.land = land
	}
	if s.land != land {
		return errors.New("Plot construction replaced its borrowed Land")
	}
	return nil
}

func (b *worldLink) queryConstructedPlotRegion(p gamecore.Provider, s *worldPlotConstruction,
	surface *terrain.Surface, epoch uint32, q *terrain.PlotRegionRequest) (out terrain.PlotRegionReply, err error) {
	defer func() { err = s.retain(err) }()
	if epoch != s.epoch || q == nil || q.Local {
		return out, errors.New("cold Plot region lacks its exact request")
	}
	call := &plotRegionCall{construction: s, surface: surface, epoch: epoch, request: q}
	if err = b.waitPlotRetirement(plotRetirementRequest{region: call, reply: make(chan error, 1)}, b.plotCallbackReceivers(p)); err != nil {
		return call.result, err
	}
	current, after, err := b.borrowPlotConstruction(epoch)
	if err != nil {
		return call.result, err
	}
	if current != s || after != surface || call.result.Request != q {
		return call.result, errors.New("cold Plot region ACK replaced its borrowed Surface or request")
	}
	return call.result, nil
}

func (b *worldLink) answerConstructedPlotRegion(call *plotRegionCall, pending *pendingSceneFrame,
	observed *worldObservation, land *window.Land) (err error) {
	s := call.construction
	defer func() { err = s.retain(err) }()
	if call.begin != nil || call.epoch != s.epoch || call.request == nil || call.request.Local {
		return errors.New("cold Plot region mixes frame or request identity")
	}
	if err = b.checkPlotConstructionWindow(s, call.surface, pending, observed, land); err != nil {
		return err
	}
	call.result, err = land.PlotRegion(call.surface, call.request)
	if err != nil {
		return err
	}
	return b.checkPlotConstructionWindow(s, call.surface, pending, observed, land)
}

func (b *worldLink) poseConstructedPlotParent(p gamecore.Provider, s *worldPlotConstruction,
	surface *terrain.Surface, request terrain.PlotPoseRequest) (err error) {
	defer func() { err = s.retain(err) }()
	if request.Incarnation != s.epoch || request.Serial == 0 || !request.ValidShape() ||
		request.FrameOperation() || request.FrameOrdinal != 0 {
		return errors.New("cold Plot POSE only admits its actual Actors/Base segment")
	}
	call := &plotPoseCall{construction: s, surface: surface, request: request}
	if err = b.waitPlotRetirement(plotRetirementRequest{pose: call, reply: make(chan error, 1)}, b.plotCallbackReceivers(p)); err != nil {
		return err
	}
	current, after, err := b.borrowPlotConstruction(request.Incarnation)
	if err != nil {
		return err
	}
	if current != s || after != surface {
		return errors.New("cold Plot POSE ACK replaced its borrowed Surface")
	}
	return nil
}

func (b *worldLink) answerConstructedPlotPose(call *plotPoseCall, pending *pendingSceneFrame,
	observed *worldObservation, land *window.Land) (err error) {
	s := call.construction
	defer func() { err = s.retain(err) }()
	q := call.request
	if call.begin != nil || q.Incarnation != s.epoch || q.Serial == 0 || !q.ValidShape() ||
		q.FrameOperation() || q.FrameOrdinal != 0 {
		return errors.New("cold Plot POSE mixes an Engine frame operation")
	}
	if err = b.checkPlotConstructionWindow(s, call.surface, pending, observed, land); err != nil {
		return err
	}
	if err = land.AdvancePlotParent(call.surface, q); err != nil {
		return err
	}
	return b.checkPlotConstructionWindow(s, call.surface, pending, observed, land)
}

func (b *worldLink) materializeConstructedPlot(p gamecore.Provider, s *worldPlotConstruction,
	surface *terrain.Surface, request terrain.PlotMaterializationRequest) (err error) {
	defer func() { err = s.retain(err) }()
	if request.Incarnation != s.epoch {
		return errors.New("cold Plot materialization has a foreign incarnation")
	}
	if err = checkPlotMaterializationBody(request); err != nil {
		return err
	}
	call := &plotMaterializationCall{construction: s, surface: surface, request: request}
	if err = b.waitPlotRetirement(plotRetirementRequest{materialize: call, reply: make(chan error, 1)}, b.plotCallbackReceivers(p)); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure != nil {
		return s.failure
	}
	if b.plotConstruction.Load() != s || !s.active || s.completed || s.epoch != request.Incarnation ||
		b.unitFrameRunning || b.unitFrameBegin != nil || b.latest.Load() != nil ||
		b.initialSurface != surface || call.constructed == nil || call.constructed == surface ||
		s.surface != call.constructed || s.land == nil {
		return errors.New("cold Plot materialization ACK lost its exact committed Surface")
	}
	b.initialSurface = call.constructed
	return nil
}

func (b *worldLink) answerConstructedPlotMaterialization(call *plotMaterializationCall,
	pending *pendingSceneFrame, observed **worldObservation, land *window.Land,
	materialize func(*terrain.Surface, terrain.PlotMaterializationRequest, func(*terrain.Surface) error) error,
) (err error) {
	s := call.construction
	defer func() { err = s.retain(err) }()
	if call.begin != nil || call.before != nil || call.frame.Incarnation != 0 || call.frame.Ordinal != 0 ||
		call.result != nil || call.constructed != nil || observed == nil || *observed != nil ||
		call.request.Incarnation != s.epoch || materialize == nil {
		return errors.New("cold Plot materialization mixes a WORLD or Engine frame")
	}
	if err = checkPlotMaterializationBody(call.request); err != nil {
		return err
	}
	if err = b.checkPlotConstructionWindow(s, call.surface, pending, *observed, land); err != nil {
		return err
	}
	err = materialize(call.surface, call.request, func(next *terrain.Surface) error {
		if err := b.checkPlotConstructionWindow(s, call.surface, pending, *observed, land); err != nil {
			return err
		}
		if next == nil || next == call.surface {
			return errors.New("cold Plot materialization produced no new Surface")
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.failure != nil {
			return s.failure
		}
		if b.plotConstruction.Load() != s || !s.active || s.completed || s.surface != call.surface ||
			s.land != land || b.latest.Load() != nil || call.constructed != nil {
			return errors.New("cold Plot materialization lost its exact Surface commit")
		}
		s.surface = next
		call.constructed = next
		return nil
	})
	if err != nil {
		return err
	}
	if call.constructed == nil {
		return errors.New("cold Plot materialization returned without its commit")
	}
	return b.checkPlotConstructionWindow(s, call.constructed, pending, *observed, land)
}
