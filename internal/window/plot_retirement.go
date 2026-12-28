//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"slices"

	"bonasusx5/internal/terrain"
)

type PlotPoseDomain = terrain.PlotPoseDomain

const (
	PlotPoseLegacy = terrain.PlotPoseLegacy
	PlotPoseSource = terrain.PlotPoseSource
)

type PlotPublications struct {
	window          *Window
	incarnation     uint32
	poseDomain      PlotPoseDomain
	lands           map[*Land]struct{}
	retiredThrough  map[uint64]uint64
	admittedThrough map[uint64]uint64
	actorHistory    map[plotActorPublicationKey]*plotActorHistory
	advanceFailure  error
}

func (l *Land) UsePlotPublications(owner *PlotPublications, incarnation uint32, domain PlotPoseDomain) error {
	if l == nil || l.root == nil || owner == nil || incarnation == 0 ||
		(domain != PlotPoseLegacy && domain != PlotPoseSource) {
		return errors.New("Plot publications require an actual live Land/incarnation")
	}
	if err := l.window.check(); err != nil {
		return err
	}
	if owner.window != nil && (owner.window != l.window || owner.incarnation != incarnation || owner.poseDomain != domain) ||
		l.plotPublications != nil && l.plotPublications != owner {
		return errors.New("Plot publications belong to another WORLD owner")
	}
	if owner.window == nil {
		owner.window, owner.incarnation, owner.poseDomain = l.window, incarnation, domain
		owner.lands = make(map[*Land]struct{})
		owner.retiredThrough = make(map[uint64]uint64)
		owner.admittedThrough = make(map[uint64]uint64)
	}
	owner.lands[l] = struct{}{}
	l.plotPublications = owner
	if owner.advanceFailure == nil {
		owner.advanceFailure = l.plotAdvanceFailure
	}
	if owner.advanceFailure != nil {
		l.plotAdvanceFailure = owner.advanceFailure
	}
	return nil
}

func (l *Land) plotContinuationError() error {
	if l.plotPublications != nil && l.plotPublications.advanceFailure != nil {
		return l.plotPublications.advanceFailure
	}
	return l.plotAdvanceFailure
}

func (l *Land) failPlotContinuation(err error) error {
	if err == nil {
		return nil
	}
	if first := l.plotContinuationError(); first != nil {
		return first
	}
	l.plotAdvanceFailure = err
	if l.plotPublications != nil {
		l.plotPublications.advanceFailure = err
	}
	return err
}

func (s *PlotPublications) Retire(request terrain.PlotRetirement) error {
	if s == nil || s.window == nil || request.Incarnation != s.incarnation || request.Serial == 0 {
		return errors.New("Plot retirement has no matching physical presentation owner")
	}
	if err := s.window.check(); err != nil {
		return err
	}

	for land := range s.lands {
		if land.root == nil || land.plotPublications != s {
			return errors.New("Plot retirement ledger retained a closed or foreign Land")
		}
		if land.units == nil {
			continue
		}
		id := placedModelOwner{serial: request.Serial}
		n := land.units.plotOwners[id]
		if n == nil {
			continue
		}
		generation := n.generation
		if n.current != nil && n.current.publicationKey.serial == request.Serial {

			generation = n.current.publicationKey.generation
		}
		if generation > request.Generation {
			continue
		}
		n.close(land.window)
		delete(land.units.plotOwners, id)
		land.units.plotOrder = slices.DeleteFunc(land.units.plotOrder, func(v placedModelOwner) bool { return v == id })

		land.report.PlotBuilders = nil
	}
	for key := range s.actorHistory {
		if key.serial == request.Serial && key.generation <= request.Generation {
			delete(s.actorHistory, key)
		}
	}
	if prior, ok := s.retiredThrough[request.Serial]; !ok || request.Generation > prior {
		s.retiredThrough[request.Serial] = request.Generation
	}
	return nil
}
