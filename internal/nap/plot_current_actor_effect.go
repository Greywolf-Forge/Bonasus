// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
)

type currentPlotEffectCall struct {
	actor  *CurrentActor
	active bool
}

func (p *CurrentPlotExecution) WithActorEffectWorld(
	tree *CurrentTree, view CurrentActorView, event CurrentAnimationEvent, target string,
	beforeWorld func() (bool, error), consume func(lsystem.DefinitionTransform) error,
) (bool, error) {
	if p == nil || p.state == nil || p.state.closed || tree == nil || p.state.tree != tree {
		return false, unsupportedCurrent("Plot EFFECT requires its open execution capability and exact tree")
	}
	state := p.state
	if state.effectCall.active {
		return false, unsupportedCurrent("Plot EFFECT cannot reenter its reached observation")
	}
	if beforeWorld == nil || consume == nil {
		return false, unsupportedCurrent("Plot EFFECT requires its synchronous lookup and consume receivers")
	}
	actor, err := currentPlotEffectActor(tree, view, event)
	if err != nil {
		return false, err
	}
	if previous := state.effectCall.actor; previous != nil && previous != actor && previous.advancing {
		return false, unsupportedCurrent("Plot EFFECT cannot nest another Actor dispatch")
	}
	state.effectCall = currentPlotEffectCall{actor: actor, active: true}
	defer func() { state.effectCall.active = false }()
	body, head := actor.physicalBody.node, &actor.events[0]
	callbacks := actor.effects.Callbacks

	object, err := tree.FindEffectTargetAV(actor.body, target)
	if err != nil || object < 0 {
		return false, err
	}
	node := tree.nodes[object]
	if !currentPlotEffectAV(node) {
		return false, unsupportedCurrent("Plot EFFECT target is not a detached available AV")
	}
	validate := func() error {
		if p.state != state || state.closed || state.tree != tree ||
			!state.effectCall.active || state.effectCall.actor != actor {
			return unsupportedCurrent("Plot EFFECT continuation lost its execution capability")
		}
		next, err := currentPlotEffectActor(tree, view, event)
		if err != nil {
			return err
		}
		if next != actor || actor.physicalBody.node != body || &actor.events[0] != head ||
			actor.effects.Callbacks != callbacks || !tree.valid(object) ||
			tree.nodes[object] != node || !currentPlotEffectAV(node) {
			return unsupportedCurrent("Plot EFFECT continuation changed its Actor, head or target allocation")
		}
		reached, err := tree.FindEffectTargetAV(actor.body, target)
		if err != nil {
			return err
		}
		if reached != object {
			return unsupportedCurrent("Plot EFFECT continuation changed its BODY target lookup")
		}
		return nil
	}

	selected, lookupErr := beforeWorld()
	if err := errors.Join(lookupErr, validate()); err != nil {
		return false, err
	}
	if !selected {
		return false, nil
	}

	world, err := tree.World(object)
	if err != nil {
		return false, err
	}
	consumeErr := consume(world)
	continuationErr := validate()
	if continuationErr == nil {
		after, err := tree.World(object)
		continuationErr = err
		if err == nil && !samePlotEffectWorld(world, after) {
			continuationErr = unsupportedCurrent("Plot EFFECT continuation changed stored target World")
		}
	}
	if err := errors.Join(consumeErr, continuationErr); err != nil {
		return false, err
	}
	return true, nil
}

func currentPlotEffectActor(tree *CurrentTree, view CurrentActorView, event CurrentAnimationEvent) (*CurrentActor, error) {
	actor, err := view.Resolve(tree)
	if err != nil {
		return nil, err
	}
	if actor.physicalCtorPhase != 3 || actor.physicalBody.pendingRetain ||
		!currentPlotEffectAV(actor.physicalBody.node) {
		return nil, unsupportedCurrent("Plot EFFECT requires its completed detached physical BODY")
	}
	if event.Kind != CurrentTextEvent || !actor.advancing || len(actor.events) == 0 ||
		!(actor.actorNow > actor.events[0].DueTime) {
		return nil, unsupportedCurrent("Plot EFFECT is outside its reached due TextKey callback")
	}
	pending := actor.events[0]
	pending.ActorTime = actor.actorNow
	if pending != event || math.Float32bits(pending.ActorTime) != math.Float32bits(event.ActorTime) ||
		math.Float32bits(pending.DueTime) != math.Float32bits(event.DueTime) {
		return nil, unsupportedCurrent("Plot EFFECT changed its reached TextKey head")
	}
	return actor, nil
}

func currentPlotEffectAV(node *plotCurrentAV) bool {
	return node != nil && node.record != nil && !node.replaced &&
		node.effectSnapshot && node.effectLifetime == nil
}

func samePlotEffectWorld(a, b lsystem.DefinitionTransform) bool {
	for index := range a.Rotation {
		if math.Float32bits(a.Rotation[index]) != math.Float32bits(b.Rotation[index]) {
			return false
		}
	}
	for index := range a.Translation {
		if math.Float32bits(a.Translation[index]) != math.Float32bits(b.Translation[index]) {
			return false
		}
	}
	return math.Float32bits(a.Scale) == math.Float32bits(b.Scale)
}
