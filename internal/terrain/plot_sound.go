// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"
	"fmt"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type PlotSoundRequest struct {
	Incarnation uint32
	Serial      uint64
	Source      nap.CurrentActorSoundSource
	Event       nap.CurrentAnimationEvent
	Name        string
	Camera      audio.ListenerPose
}

type PlotSoundReceiver func(nap.CurrentActorSoundSource, nap.CurrentAnimationEvent, string) error

func (b *PlotCurrentBuilder) ValidateSoundSource(source nap.CurrentActorSoundSource, event nap.CurrentAnimationEvent) error {
	if b == nil || b.tree == nil || !b.constructed || b.resetting || b.retiring || b.pending != nil {
		return errors.New("Plot SOUND is outside its current physical builder lifetime")
	}
	if _, err := source.Resolve(b.tree, event); err != nil {
		return fmt.Errorf("Plot SOUND SDK association: %w", err)
	}
	return nil
}

func dispatchPlotSoundTokens(payload string, receive func(string) error) error {
	if receive == nil {
		return errors.New("Plot SOUND has no reached sound receiver")
	}
	return presentation.DispatchAnimationSoundTokens(payload, receive)
}
