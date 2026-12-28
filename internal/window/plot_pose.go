//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/terrain"
)

func (l *Land) AdvancePlotParent(expected *terrain.Surface, request terrain.PlotPoseRequest) (err error) {
	if request.FrameOperation() {
		return l.applyPlotFrameOperation(expected, request)
	}
	if l == nil || l.root == nil {
		return errors.New("Plot POSE has no live Land")
	}
	if err := l.window.check(); err != nil {
		return err
	}
	return l.advancePlotPose(expected, request)
}

func (l *Land) advancePlotPose(expected *terrain.Surface, request terrain.PlotPoseRequest) (err error) {
	if err := l.plotContinuationError(); err != nil {
		return err
	}
	owner := l.plotPublications
	if expected == nil || l.source != expected || owner == nil ||
		owner.window != l.window || owner.poseDomain != PlotPoseSource ||
		request.Incarnation == 0 || owner.incarnation != request.Incarnation ||
		l.unitFrameIncarnation != request.Incarnation || request.Serial == 0 ||
		request.Publication == nil || request.Publication.Parent == nil {
		return errors.New("Plot POSE lost its exact BEGIN surface or publication owner")
	}
	if _, attached := owner.lands[l]; !attached {
		return errors.New("Plot POSE Land is detached from its publication owner")
	}
	if request.Phase != terrain.PlotPoseActors && request.Phase != terrain.PlotPoseBase {
		return errors.New("Plot POSE has no reached Actors or Base segment")
	}
	if request.Phase == terrain.PlotPoseActors && request.Host.AnimationDisabled {
		return errors.New("Plot Actors POSE was not reached by its Host gate")
	}
	if retired, exists := owner.retiredThrough[request.Serial]; exists && request.Generation <= retired {
		return errors.New("Plot POSE targets a withdrawn publication")
	}
	id := placedModelOwner{serial: request.Serial}
	if l.units == nil {
		return errors.New("Plot POSE has no materialized execution")
	}
	n := l.units.plotOwners[id]
	if n == nil || n.current == nil {
		return errors.New("Plot POSE has no materialized execution")
	}
	current := n.current
	key := plotActorPublicationKey{request.Serial, request.Generation}
	if current.released || current.source != request.Publication || current.publicationKey != key ||
		current.parent == nil || current.parentExecution == nil {
		return errors.New("Plot POSE differs from its materialized execution")
	}

	prior := 0
	if history := owner.actorHistory[key]; history != nil {
		if history.publication != request.Publication {
			return errors.New("Plot POSE graph history changed its publication")
		}
		prior = len(history.changes)
	}
	if current.actorChanges != prior {
		return errors.New("Plot POSE execution lacks its full acknowledged graph history")
	}
	relief, _ := l.source.LightingSource()
	if relief == nil {
		return errors.New("Plot POSE has no actual relief")
	}

	host := request.Host
	prepare := func() error {
		if host.Sun != nil {
			if err := current.parent.ExchangeRootSunLight(host.Sun); err != nil {
				return err
			}
		}
		n.host = &host
		return nil
	}
	defer func() { err = l.failPlotContinuation(err) }()
	switch request.Phase {
	case terrain.PlotPoseActors:
		err = relief.AdvancePlotActorsWithReceivers(current.source.Parent, current.parent,
			current.parentExecution, request.PoseTime, &host, prepare, terrain.PlotAnimationReceivers{Sound: l.currentPlotSoundReceiver(id, n), Effect: l.currentPlotEffectReceiver(id, n)})
	case terrain.PlotPoseBase:
		err = relief.AdvancePlotBase(current.source.Parent, current.parent,
			current.parentExecution, request.PoseTime, &host, prepare)
	}
	if err != nil {
		return fmt.Errorf("Plot %d generation %d POSE phase %d: %w", request.Serial, request.Generation, request.Phase, err)
	}
	return nil
}
