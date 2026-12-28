// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type PlotEffectRequest struct {
	Incarnation uint32
	Serial      uint64
	Actor       nap.CurrentActorView
	Event       nap.CurrentAnimationEvent
	Payload     string
}

type PlotEffectObservation func(
	target string,
	beforeWorld func() (bool, error),
	consume func(lsystem.DefinitionTransform) error,
) (bool, error)

type PlotAnimationReceivers struct {
	Sound  PlotSoundReceiver
	Effect PlotEffectReceiver
}

type PlotEffectReceiver func(nap.CurrentActorView, nap.CurrentAnimationEvent, string) error

func (b *PlotCurrentBuilder) ResolveEffectActor(view nap.CurrentActorView) (*nap.CurrentActor, error) {
	if b == nil || b.tree == nil || !b.constructed || b.resetting || b.retiring || b.pending != nil {
		return nil, errors.New("Plot EFFECT is outside its current physical builder lifetime")
	}
	return view.Resolve(b.tree)
}
