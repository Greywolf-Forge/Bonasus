//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

type plotActorPublicationKey struct {
	serial, generation uint64
}

type plotActorHistory struct {
	publication *terrain.PlotCurrent
	changes     []*nap.CurrentActorGraphChange
}

func (s *PlotPublications) ApplyActorChanges(request terrain.PlotActorChanges) error {
	if s == nil || s.window == nil || request.Incarnation != s.incarnation || request.Serial == 0 ||
		request.Publication == nil || request.Publication.Parent == nil || len(request.Changes) == 0 {
		return errors.New("Plot graph change lacks its exact WORLD publication")
	}
	if err := s.window.check(); err != nil {
		return err
	}
	if s.advanceFailure != nil {
		return s.advanceFailure
	}
	if generation, retired := s.retiredThrough[request.Serial]; retired && request.Generation <= generation {
		return errors.New("Plot graph change targets a withdrawn publication")
	}
	for _, change := range request.Changes {
		if change == nil {
			return errors.New("Plot graph change contains a NULL change")
		}
	}
	key := plotActorPublicationKey{request.Serial, request.Generation}
	history := s.actorHistory[key]
	prior := 0
	if history != nil {
		if history.publication != request.Publication {
			return errors.New("Plot graph generation changed its immutable publication")
		}
		prior = len(history.changes)
	}

	var receivers []*plotCurrentScene
	seen := make(map[*plotCurrentScene]bool)
	for land := range s.lands {
		if land.root == nil || land.window != s.window || land.plotPublications != s {
			return errors.New("Plot graph ledger retained a closed or foreign Land")
		}
		if land.units == nil {
			continue
		}
		nodes := land.units.plotOwners[placedModelOwner{serial: request.Serial}]
		if nodes == nil {
			continue
		}
		current := nodes.current
		if current == nil || current.released ||
			current.source != request.Publication || current.publicationKey != key || current.parent == nil || current.parentExecution == nil {
			return errors.New("Plot graph change has no matching physical execution")
		}
		if current.actorChanges != prior {
			return errors.New("Plot graph execution lost its acknowledged history prefix")
		}
		if !seen[current] {
			seen[current] = true
			receivers = append(receivers, current)
		}
	}
	if len(receivers) == 0 {
		return errors.New("Plot graph change has no materialized Window execution")
	}
	if history == nil {
		history = &plotActorHistory{publication: request.Publication}
		if s.actorHistory == nil {
			s.actorHistory = make(map[plotActorPublicationKey]*plotActorHistory)
		}
		s.actorHistory[key] = history
	}
	for _, change := range request.Changes {

		history.changes = append(history.changes, change)
		for _, current := range receivers {
			current.drawPrepared = false
			if err := current.parentExecution.ApplyActorChange(current.parent, change); err != nil {
				s.advanceFailure = fmt.Errorf("Plot %d generation %d graph revision %d: %w",
					request.Serial, request.Generation, len(history.changes), err)
				return s.advanceFailure
			}
			current.actorChanges++
		}
	}
	return nil
}

func (l *Land) restorePlotActorHistory(serial, generation uint64, current *plotCurrentScene) error {
	if err := l.plotContinuationError(); err != nil {
		return err
	}
	if l.plotPublications == nil {
		return nil
	}
	history := l.plotPublications.actorHistory[plotActorPublicationKey{serial, generation}]
	if history == nil {
		return nil
	}
	if current == nil || current.released || current.source != history.publication ||
		current.publicationKey != (plotActorPublicationKey{serial, generation}) ||
		current.parent == nil || current.parentExecution == nil || current.actorChanges != 0 {
		return l.failPlotContinuation(errors.New("Plot history requires its fresh exact execution"))
	}
	for _, change := range history.changes {
		if err := current.parentExecution.ApplyActorChange(current.parent, change); err != nil {
			return l.failPlotContinuation(fmt.Errorf("Plot %d generation %d restore revision %d: %w",
				serial, generation, current.actorChanges+1, err))
		}
		current.actorChanges++
	}
	return nil
}
