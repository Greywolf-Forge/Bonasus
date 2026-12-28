//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/terrain"
)

func (l *Land) MaterializePlotParent(expected *terrain.Surface, request terrain.PlotMaterializationRequest, commit func(*terrain.Surface) error) (err error) {
	if l == nil || l.root == nil {
		return errors.New("Plot materialization has no live Land")
	}
	owner := l.plotPublications
	check := func() error {
		if err := l.window.check(); err != nil {
			return err
		}
		if err := l.plotContinuationError(); err != nil {
			return err
		}
		if l.root == nil || expected == nil || l.source != expected || owner == nil ||
			l.plotPublications != owner || owner.window != l.window || owner.poseDomain != PlotPoseSource ||
			request.Incarnation == 0 || owner.incarnation != request.Incarnation ||
			l.unitFrameIncarnation != request.Incarnation || l.units == nil {
			return errors.New("Plot materialization lost its exact BEGIN surface or publication owner")
		}
		if _, attached := owner.lands[l]; !attached {
			return errors.New("Plot materialization Land is detached from its publication owner")
		}
		return nil
	}
	if err = check(); err != nil {
		return err
	}
	defer l.window.holdRenderer()()
	body := request.Body.Clone()
	if commit == nil || body.Serial == 0 || body.Ground == 0 || body.Serial == body.Ground ||
		body.Host == nil || body.Preparing != nil || body.RegionRequest != nil {
		return errors.New("Plot materialization lacks its detached BODY or commit")
	}
	var publication *terrain.PlotCurrent
	switch request.Kind {
	case terrain.PlotMaterializationCompleted:
		if body.Generation == 0 || body.Published == nil || body.Published.Current == nil ||
			body.Published.Current.Parent == nil || body.Published.Current.Ground == nil {
			return errors.New("Plot materialization lacks its completed CURRENT")
		}
		publication = body.Published.Current
	case terrain.PlotMaterializationEmptyReset:
		if body.Published != nil || body.Departure != nil {
			return errors.New("Plot empty reset still carries a publication or departure")
		}
	default:
		return errors.New("Plot materialization has an unknown operation")
	}
	host := *body.Host
	body.Host = &host
	if retired, exists := owner.retiredThrough[body.Serial]; exists && body.Generation <= retired {
		return errors.New("Plot materialization targets a withdrawn publication")
	}
	if admitted, exists := owner.admittedThrough[body.Serial]; exists && body.Generation < admitted {
		return errors.New("Plot materialization precedes an admitted publication")
	}
	key := plotActorPublicationKey{body.Serial, body.Generation}
	if history := owner.actorHistory[key]; history != nil && history.publication != publication {
		return errors.New("Plot materialization differs from its acknowledged graph history")
	}
	id := placedModelOwner{serial: body.Serial}
	if n := l.units.plotOwners[id]; n != nil && n.current != nil {
		if request.Kind == terrain.PlotMaterializationEmptyReset {
			return errors.New("Plot empty reset lacks the actual retirement of its execution")
		}
		if n.current.source == publication || n.current.publicationKey == key {
			return errors.New("Plot materialization cannot replay an already materialized CURRENT")
		}
	}

	at, count := -1, 0
	var hosts map[int]terrain.PlotHostState
	for i, prior := range expected.PlotOwnerRows() {
		count++
		if prior.Serial == body.Serial {
			if at >= 0 || prior.Ground != body.Ground || body.Generation < prior.Generation {
				return errors.New("Plot materialization does not replace one exact BODY")
			}
			switch request.Kind {
			case terrain.PlotMaterializationCompleted:
				if body.Generation == prior.Generation ||
					prior.Published != nil && prior.Published.Current == publication {
					return errors.New("Plot materialization does not replace one older exact BODY")
				}
			case terrain.PlotMaterializationEmptyReset:
				if prior.Published != nil {
					retired, ok := owner.retiredThrough[body.Serial]
					if body.Generation == prior.Generation || !ok || retired < prior.Generation {
						return errors.New("Plot empty reset lacks its acknowledged publication retirement")
					}
				}
			}
			at = i
			continue
		}

		if prior.Published != nil && prior.Published.Current != nil {
			if n := l.units.plotOwners[placedModelOwner{serial: prior.Serial}]; n != nil &&
				n.current != nil && !n.current.released && n.host != nil &&
				n.current.source == prior.Published.Current &&
				n.current.publicationKey == (plotActorPublicationKey{prior.Serial, prior.Generation}) &&
				(prior.Host == nil || *prior.Host != *n.host) {
				if hosts == nil {
					hosts = make(map[int]terrain.PlotHostState)
				}
				hosts[i] = *n.host
			}
		}
	}
	if at < 0 {
		at = count
	}
	next := expected.WithPlotBody(at, body, hosts)
	defer func() { err = l.failPlotContinuation(err) }()
	var live bool
	if live, err = l.applyPlotBody(next, body, false); err != nil {
		return err
	}
	if !live {
		return errors.New("Plot materialization did not retain its requested physical BODY")
	}
	l.deferPlotProjection(next, id)
	if err = check(); err != nil {
		return err
	}
	n := l.units.plotOwners[id]
	if n == nil || n.generation != body.Generation || n.host == nil || *n.host != host {
		return errors.New("Plot materialization did not bind its exact physical BODY")
	}
	if request.Kind == terrain.PlotMaterializationEmptyReset {
		if n.current != nil || len(n.models) != 0 || len(n.assets) != 0 ||
			n.parent == nil || n.ground == nil || n.parent == n.ground {
			return errors.New("Plot empty reset did not materialize its empty physical BODY")
		}
	} else {
		if n.current == nil {
			return errors.New("Plot materialization did not create its actual execution")
		}
		current := n.current
		if current.released || current.source != publication || current.publicationKey != key ||
			current.parent == nil || current.ground == nil || current.parent == current.ground ||
			current.parent == publication.Parent.CurrentTree || current.ground == publication.Ground.CurrentTree ||
			current.parentExecution == nil || current.groundExecution == nil {
			return errors.New("Plot materialization did not bind its exact Parent/Ground execution")
		}
		prior := 0
		if history := owner.actorHistory[key]; history != nil {
			if history.publication != publication {
				return errors.New("Plot materialization changed its graph publication")
			}
			prior = len(history.changes)
		}
		if current.actorChanges != prior {
			return errors.New("Plot materialization lacks its complete acknowledged graph prefix")
		}
	}
	l.plotCommit = true
	err = commit(next)
	l.plotCommit = false
	if err != nil {
		return err
	}

	l.source = next
	return nil
}
