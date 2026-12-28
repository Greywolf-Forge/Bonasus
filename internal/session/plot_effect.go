//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

type plotEffectQueries struct {
	provider    gamecore.Provider
	host        *services
	binding     *entityBinding
	body        *terrain.PlotBody
	builder     *terrain.PlotCurrentBuilder
	incarnation uint32
	view        nap.CurrentActorView
	actor       *nap.CurrentActor
}

func (q plotEffectQueries) check() error {
	if err := Check(q.provider); err != nil {
		return err
	}
	if q.host == nil || activeClient.Load().host != q.host || q.binding == nil || q.body == nil ||
		q.binding.Kind != PlotParentEntity || q.binding.Serial == 0 ||
		q.binding.PlotBody != q.body || q.body.Serial != q.binding.Serial ||
		q.binding.plotCurrent != q.builder || q.builder == nil {
		return errors.New("Plot EFFECT is outside its current Parent/builder lifetime")
	}
	holder := q.host.entities.plotHolders[q.binding.Serial]
	if holder == nil || q.host.entities.byHolder[holder] != q.binding || q.binding.sdk == 0 {
		return errors.New("Plot EFFECT lost its actual SDK Plot allocation")
	}
	if !q.host.render.live || q.incarnation == 0 || q.host.render.epoch != q.incarnation {
		return errors.New("Plot EFFECT has a stale renderer incarnation")
	}
	actor, err := q.builder.ResolveEffectActor(q.view)
	if err != nil {
		return err
	}
	if actor != q.actor {
		return errors.New("Plot EFFECT changed its actual SDK Actor association")
	}
	return nil
}

func ReceivePlotEffect(p gamecore.Provider, request terrain.PlotEffectRequest, observe terrain.PlotEffectObservation) error {
	if err := Check(p); err != nil {
		return err
	}
	if observe == nil {
		return errors.New("Plot EFFECT lacks its current Window observation")
	}
	h := activeClient.Load().host
	b := h.entities.byHolder[h.entities.plotHolders[request.Serial]]
	if b == nil || b.Serial != request.Serial || b.plotCurrent == nil {
		return errors.New("Plot EFFECT request has no current Parent allocation")
	}
	actor, err := b.plotCurrent.ResolveEffectActor(request.Actor)
	if err != nil {
		return err
	}
	q := plotEffectQueries{provider: p, host: h, binding: b, body: b.PlotBody,
		builder: b.plotCurrent, incarnation: request.Incarnation, view: request.Actor, actor: actor}

	adapter := func(target string, before func(animationEffectNode) (bool, error), consume func(lsystem.DefinitionTransform) error) (bool, error) {
		return observe(target, func() (bool, error) { return before(nil) }, consume)
	}
	return h.receivePlotEffect(q, request.Payload, adapter, nil)
}

func (h *services) plotConstructionEffect(p gamecore.Provider, b *entityBinding, builder *terrain.PlotCurrentBuilder) terrain.PlotEffectReceiver {
	return func(view nap.CurrentActorView, event nap.CurrentAnimationEvent, payload string) error {
		actor, err := builder.ResolveEffectActor(view)
		if err != nil {
			return err
		}
		q := plotEffectQueries{provider: p, host: h, binding: b, body: b.PlotBody,
			builder: builder, incarnation: h.render.epoch, view: view, actor: actor}
		return h.receivePlotEffect(q, payload, nil, func() (nap.CurrentAVReference, error) {
			if err := q.check(); err != nil {
				return nap.CurrentAVReference{}, err
			}
			return actor.ObserveEffectBody(event)
		})
	}
}

func (h *services) receivePlotEffect(q plotEffectQueries, payload string, observe animationEffectObservation, body func() (nap.CurrentAVReference, error)) error {
	if err := q.check(); err != nil {
		return err
	}
	_, err := dispatchAnimationEffect(payload, animationEffectServices{
		body:    body,
		observe: observe,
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
				return world, errors.New("EFFECT lacks its observed landscape alpha flag")
			}
			if *h.entities.initialAlpha {
				return world, nil
			}
			land, ok := h.landscape.(*terrain.Relief)
			if !ok || land == nil {
				return world, errors.New("Plot EFFECT needs the current actual terrain sampler")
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
			calls.isolation = h.plotOrdinaryEffectIsolation(q)
			return h.ordinaryEffects.constructAt(TriggeredEffect{ID: id}, world, calls)
		},
		associate: func(instance *ordinaryEffectInstance) error {
			if err := q.check(); err != nil {
				return err
			}

			return h.associateAnimationEffectSource(q.actor, instance)
		},
	})
	return errors.Join(err, q.check())
}
