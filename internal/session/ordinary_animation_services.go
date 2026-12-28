//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

type ordinaryActorBodyReader func(*nap.CurrentActor) (nap.CurrentAVReference, error)
type ordinaryActorSoundReader func(*nap.CurrentActor, nap.CurrentAnimationEvent) (nap.CurrentAVReference, bool, error)

func (h *services) ordinaryKFMConstruction(p gamecore.Provider, m *ordinaryEffectModel, body ordinaryActorBodyReader, sound ordinaryActorSoundReader) ordinaryEffectKFMConstruction {
	return ordinaryEffectKFMConstruction{
		assets: h.graphicsAssets, index: h.animationAssociations, incarnation: h.render.epoch,
		body: body,
		pageMax: func() (int32, error) {
			if !h.animationDefaultsKnown {
				return 0, errors.New("ordinary wrapper default was not initialized by WORLD")
			}
			return h.defaultAnimationPageMax, nil
		},
		setDefaultPageMax:   func(v int32) { h.defaultAnimationPageMax = v },
		initializeCallbacks: func() error { h.entities.initializeAnimationTextReceiver(); return nil },
		bindCalls: func(a *ordinaryEffectAnimation) presentation.UnitPathServices {
			q := ordinaryAnimationQueries{provider: p, host: h, model: m, animation: a}
			return presentation.UnitPathServices{
				Queries:      q,
				SelectFrozen: func(uint16) error { return q.check() },
				Command: func(command presentation.UnitTextCommand) error {
					if err := q.check(); err != nil {
						return err
					}
					switch command.Kind {
					case presentation.UnitTextSound:
						return h.ordinarySoundCommand(q, command, sound)
					case presentation.UnitTextEffect:
						return h.ordinaryEffectCommand(q, command)
					default:
						return errors.New("ordinary text receiver received an unknown parsed command")
					}
				},
			}
		},
	}
}

func (h *services) ordinarySoundCommand(q ordinaryAnimationQueries, command presentation.UnitTextCommand, read ordinaryActorSoundReader) error {
	return q.animation.sound(command, ordinaryAnimationSoundCalls{
		read:     read,
		validate: q.check,
		observe:  h.observeUnitAudioContext,
		dispatch: func(name string, source entitySoundSource) (entityAudioLease, error) {

			queries := entitySoundSDKQueries{provider: q.provider, host: h, validateOwner: source.validate}
			return h.dispatchEntitySound(name, 0, queries, source)
		},
	})
}

func (h *services) ordinaryEffectCommand(q ordinaryAnimationQueries, command presentation.UnitTextCommand) error {
	actor := q.animation.wrapper.Actor()
	_, err := dispatchAnimationEffect(command.Payload, animationEffectServices{
		body: func() (nap.CurrentAVReference, error) {
			if err := q.check(); err != nil {
				return nap.CurrentAVReference{}, err
			}
			return actor.ObserveEffectBody(command.Event)
		},
		lookup: func(name string) (animationEffectSelection, error) {
			if err := q.check(); err != nil {
				return animationEffectSelection{}, err
			}
			return h.readAnimationEffectSelection(q.provider, name)
		},
		disabled: func() (bool, error) {
			if err := q.check(); err != nil {
				return false, err
			}
			return ClientOption(q.provider, true, 6)
		},
		sticky: func(id int) (bool, error) {
			if err := q.check(); err != nil {
				return false, err
			}
			return h.readAnimationEffectSticky(q.provider, id)
		},
		ground: func(world lsystem.DefinitionTransform) (lsystem.DefinitionTransform, error) {
			if err := q.check(); err != nil {
				return world, err
			}
			if h.entities.initialAlpha == nil {
				return world, errors.New("ordinary EFFECT lacks its observed landscape alpha flag")
			}
			if *h.entities.initialAlpha {
				return world, nil
			}
			land, ok := h.landscape.(*terrain.Relief)
			if !ok || land == nil {
				return world, errors.New("ordinary EFFECT lacks the actual terrain sampler")
			}
			water := land.WaterElevation()
			height, err := land.HeightAt(world.Translation, false)
			if err != nil {
				return world, err
			}
			return groundAnimationEffect(world, height, water), nil
		},
		construct: func(id int, world lsystem.DefinitionTransform) (*ordinaryEffectInstance, error) {
			calls := h.ordinaryEffectCalls(q.provider)
			calls.resolve = func(selected int) (TriggeredEffect, error) {
				if err := q.check(); err != nil {
					return TriggeredEffect{}, err
				}
				return h.readOrdinaryEffectDefinition(q.provider, selected)
			}
			return h.ordinaryEffects.constructAt(TriggeredEffect{ID: id}, world, calls)
		},
		associate: func(instance *ordinaryEffectInstance) error {
			if err := q.check(); err != nil {
				return err
			}
			return h.associateAnimationEffectSource(actor, instance)
		},
	})
	return err
}
