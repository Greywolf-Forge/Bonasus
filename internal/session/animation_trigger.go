// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type AnimationTrigger struct {
	presentation.UnitTextCommand
	Target, Effect string   `json:",omitempty"`
	Sounds         []string `json:",omitempty"`
	Found          bool
}

func ObserveAnimationTrigger(actor *nap.CurrentActor, command presentation.UnitTextCommand) (AnimationTrigger, error) {
	return ObserveAnimationTriggerWithTarget(actor, command, nil)
}

func ObserveAnimationTriggerWithTarget(actor *nap.CurrentActor, command presentation.UnitTextCommand, visit func(string, nap.CurrentAVReference) error) (AnimationTrigger, error) {
	result := AnimationTrigger{UnitTextCommand: command}
	switch command.Kind {
	case presentation.UnitTextEffect:
		var ok bool
		result.Target, result.Effect, ok = presentation.AnimationEffectNames(command.Payload)
		if !ok {
			return result, nil
		}
		ref, err := animationEffectTarget(func() (nap.CurrentAVReference, error) { return actor.ObserveEffectBody(command.Event) }, result.Target)
		result.Found = err == nil && !ref.IsNull()
		if result.Found && visit != nil {
			err = visit(result.Effect, ref)
		}
		return result, err
	case presentation.UnitTextSound:
		_, admitted, err := actor.ObserveSoundBody(command.Event)
		if err != nil || !admitted {
			return result, err
		}
		result.Found = true
		err = presentation.DispatchAnimationSoundTokens(command.Payload, func(name string) error {
			result.Sounds = append(result.Sounds, name)
			return nil
		})
		return result, err
	default:
		return result, errors.New("invalid live animation command")
	}
}
