//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type ordinaryAnimationSoundCalls struct {
	read     ordinaryActorSoundReader
	validate func() error
	observe  func(*audio.Output) (audio.EntityContext, error)
	dispatch func(string, entitySoundSource) (entityAudioLease, error)
}

func (a *ordinaryEffectAnimation) sound(command presentation.UnitTextCommand, calls ordinaryAnimationSoundCalls) error {
	read := calls.read
	if read == nil {
		return &nap.UnsupportedCurrent{Operation: "ordinary SOUND lacks its pending Actor BODY borrow"}
	}
	actor := a.wrapper.Actor()
	body, admitted, err := read(actor, command.Event)
	if err != nil || !admitted {
		return err
	}
	check := func() error {
		if err := calls.validate(); err != nil {
			return err
		}

		current, ok, err := read(actor, command.Event)
		if err != nil {
			return err
		}
		if !ok || current != body {
			return errors.New("ordinary SOUND changed its actual callback BODY")
		}
		return nil
	}
	source := entitySoundSource{
		origin:  soundOrigin{event: &command.Event},
		hasRoot: true, validate: check, observe: calls.observe,
		locate: func() ([3]float32, error) {
			if err := check(); err != nil {
				return [3]float32{}, err
			}
			tree, root, err := body.Resolve()
			if err != nil {
				return [3]float32{}, err
			}
			world, err := tree.World(root)
			if err != nil {
				return [3]float32{}, err
			}
			for _, v := range world.Translation {
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					return [3]float32{}, errors.New("ordinary SOUND has nonfinite stored BODY WORLD")
				}
			}
			return world.Translation, nil
		},
	}
	return presentation.DispatchAnimationSoundTokens(command.Payload, func(name string) error {
		voice, err := calls.dispatch(name, source)
		if err != nil && voice.handle > 0 {
			if cleanup := voice.stop(); cleanup != nil {

				previous := a.retireAudioDebt
				a.retireAudioDebt = func() error {
					if previous != nil {
						if err := previous(); err != nil {
							return err
						}
						previous = nil
					}
					return voice.stop()
				}
				return errors.Join(err, cleanup)
			}
		}
		return err
	})
}
