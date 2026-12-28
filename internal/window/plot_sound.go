//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

func (l *Land) SetPlotSoundReceiver(receive func(terrain.PlotSoundRequest) error) {
	if l != nil {
		l.plotSoundReceiver = receive
	}
}

func (l *Land) currentPlotSoundReceiver(id placedModelOwner, n *plotNodes) terrain.PlotSoundReceiver {
	current, incarnation := n.current, l.unitFrameIncarnation
	return func(source nap.CurrentActorSoundSource, event nap.CurrentAnimationEvent, name string) error {
		check := func() error {
			if l.units == nil || l.units.plotOwners[id] != n || n.current != current || l.unitFrameIncarnation != incarnation || incarnation == 0 || id.serial == 0 || id.bridge {
				return errors.New("Plot SOUND lost its applied renderer owner/incarnation")
			}
			if l.plotSoundReceiver == nil {
				return errors.New("Plot SOUND lacks its SDK rendezvous")
			}
			return nil
		}
		if err := check(); err != nil {
			return err
		}
		pose, _ := l.currentAudioListenerPose()
		if err := l.plotSoundReceiver(terrain.PlotSoundRequest{Incarnation: incarnation, Serial: id.serial, Source: source, Event: event, Name: name, Camera: pose}); err != nil {
			return err
		}
		return check()
	}
}
