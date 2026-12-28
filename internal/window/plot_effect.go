//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

func (l *Land) SetPlotEffectReceiver(receive func(terrain.PlotEffectRequest, terrain.PlotEffectObservation) error) {
	if l != nil {
		l.plotEffectReceiver = receive
	}
}

func (l *Land) currentPlotEffectReceiver(id placedModelOwner, n *plotNodes) terrain.PlotEffectReceiver {
	current, incarnation := n.current, l.unitFrameIncarnation
	return func(view nap.CurrentActorView, event nap.CurrentAnimationEvent, payload string) error {
		check := func() error {
			if l.root == nil || l.units == nil || l.units.plotOwners[id] != n ||
				n.current != current || current == nil || current.released ||
				current.parent == nil || current.parentExecution == nil ||
				l.unitFrameIncarnation != incarnation || incarnation == 0 || id.serial == 0 || id.bridge {
				return errors.New("Plot EFFECT lost its applied renderer owner/incarnation")
			}
			if l.plotEffectReceiver == nil {
				return errors.New("Plot EFFECT lacks its SDK rendezvous")
			}
			return l.window.check()
		}
		if err := check(); err != nil {
			return err
		}
		observe := func(target string, beforeWorld func() (bool, error), consume func(lsystem.DefinitionTransform) error) (bool, error) {
			if err := check(); err != nil {
				return false, err
			}
			handled, err := current.parentExecution.WithActorEffectWorld(current.parent, view, event, target, beforeWorld, consume)
			if err = errors.Join(err, check()); err != nil {
				return false, err
			}
			return handled, nil
		}
		request := terrain.PlotEffectRequest{Incarnation: incarnation, Serial: id.serial, Actor: view, Event: event, Payload: payload}
		err := l.plotEffectReceiver(request, observe)
		return errors.Join(err, check())
	}
}
