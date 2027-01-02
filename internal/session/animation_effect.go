// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type animationEffectSelection struct {
	ID                 int
	Projectile, Sticky bool
	OtherFamily        bool
}

type animationEffectNode func() (nap.CurrentAVReference, error)

type animationEffectObservation func(
	target string,
	beforeWorld func(animationEffectNode) (bool, error),
	consume func(lsystem.DefinitionTransform) error,
) (bool, error)

type animationEffectServices struct {
	body      func() (nap.CurrentAVReference, error)
	observe   animationEffectObservation
	lookup    func(string) (animationEffectSelection, error)
	attach    func(string, nap.CurrentAVReference) (bool, error)
	ground    func(lsystem.DefinitionTransform) (lsystem.DefinitionTransform, error)
	construct func(int, lsystem.DefinitionTransform) (*ordinaryEffectInstance, error)
	associate func(*ordinaryEffectInstance) error
	disabled  func() (bool, error)
	sticky    func(int) (bool, error)
}

func dispatchAnimationEffect(payload string, calls animationEffectServices) (bool, error) {
	target, name, parsed := presentation.AnimationEffectNames(payload)
	if !parsed {
		return false, nil
	}
	observe := calls.observe
	if observe == nil {
		observe = func(target string, beforeWorld func(animationEffectNode) (bool, error), consume func(lsystem.DefinitionTransform) error) (bool, error) {
			return observeLiveAnimationEffect(calls.body, target, beforeWorld, consume)
		}
	}

	active, lookupReached, allowed, consumeReached, completed := true, false, false, false, false
	var selected animationEffectSelection
	var node nap.CurrentAVReference
	var outerDisabled, attached bool
	var failure error
	fail := func(err error) error {
		if failure == nil {
			failure = err
		}
		return failure
	}
	beforeWorld := func(castNode animationEffectNode) (bool, error) {
		if !active {
			return false, errors.New("EFFECT observation continuation has ended")
		}
		if failure != nil {
			return false, failure
		}
		if lookupReached {
			return false, fail(errors.New("EFFECT observation replayed its selection"))
		}
		lookupReached = true
		if calls.lookup == nil {
			return false, fail(errors.New("EFFECT lacks its live CvEffectInfo lookup"))
		}
		var err error
		selected, err = calls.lookup(name)
		if err = fail(err); err != nil {
			return false, err
		}
		if selected.ID < 0 {
			if selected.OtherFamily && calls.attach != nil {
				if castNode == nil {
					return false, fail(errors.New("EFFECT lacks the physical attachment target"))
				}
				target, err := castNode()
				if err != nil {
					return false, fail(err)
				}
				if target.IsNull() {
					return false, fail(errors.New("EFFECT attachment target is not a NiNode"))
				}
				attached, err = calls.attach(name, target)
				return false, fail(err)
			}
			return false, nil
		}
		if selected.Sticky {

			if castNode == nil {
				return false, fail(&nap.UnsupportedCurrent{Operation: "animation effect: retained NiNode target is missing"})
			}
			node, err = castNode()
			if err = fail(err); err != nil {
				return false, err
			}
			if calls.disabled == nil {
				return false, fail(&nap.UnsupportedCurrent{Operation: "animation effect: profile filter is missing"})
			}
			outerDisabled, err = calls.disabled()
			if err = fail(err); err != nil {
				return false, err
			}
			if outerDisabled {

				if calls.associate == nil {
					return false, fail(errors.New("animation effect: context lookup is missing"))
				}
				if err := fail(calls.associate(nil)); err != nil {
					return false, err
				}
				completed = true
				return false, nil
			}
			if node.IsNull() {
				return false, fail(&nap.UnsupportedCurrent{Operation: "animation effect: target is not a NiNode"})
			}
		}
		allowed = true
		return true, nil
	}
	consume := func(world lsystem.DefinitionTransform) error {
		if !active {
			return errors.New("EFFECT observation continuation has ended")
		}
		if failure != nil {
			return failure
		}
		if !allowed || consumeReached {
			return fail(errors.New("EFFECT observation consumed outside its selected suffix"))
		}
		consumeReached = true
		var err error
		if !selected.Sticky && !selected.Projectile {
			if calls.ground == nil {
				return fail(errors.New("EFFECT lacks its reached landscape receiver"))
			}
			world, err = calls.ground(world)
			if err = fail(err); err != nil {
				return err
			}
		}
		if calls.construct == nil {
			return fail(errors.New("animation effect: constructor is unavailable"))
		}
		instance, err := calls.construct(selected.ID, world)
		if err = fail(err); err != nil {
			return err
		}
		if selected.Sticky {

			if calls.sticky == nil {
				return fail(errors.New("animation effect: CvEffectInfo sticky query is missing"))
			}
			retain, err := calls.sticky(selected.ID)
			if err = fail(err); err != nil {
				return err
			}
			if retain {
				if instance == nil || instance.model == nil {
					return fail(&nap.UnsupportedCurrent{Operation: "animation effect: factory returned a null wrapper or model"})
				}
				if err := fail(instance.model.attachment.Set(node)); err != nil {
					return err
				}
			}
		}
		if calls.associate == nil {
			return fail(errors.New("animation effect: context lookup is missing"))
		}
		if err := fail(calls.associate(instance)); err != nil {
			return err
		}
		completed = true
		return nil
	}
	defer func() { active = false }()
	observed, err := observe(target, beforeWorld, consume)
	active = false
	if failure != nil {
		if err != nil && !errors.Is(err, failure) {
			return false, errors.Join(failure, err)
		}
		return false, failure
	}
	if err != nil {
		return false, err
	}
	if attached {
		if observed || consumeReached || completed {
			return false, errors.New("EFFECT attachment also consumed the ordinary effect suffix")
		}
		return true, nil
	}
	if outerDisabled {
		if observed || consumeReached || !completed {
			return false, errors.New("disabled sticky observation invented a WORLD suffix")
		}
		return true, nil
	}
	if observed != completed || allowed && !completed {
		return false, errors.New("EFFECT observation ended without its actual completed suffix")
	}
	return observed, nil
}

func animationEffectTarget(body func() (nap.CurrentAVReference, error), target string) (nap.CurrentAVReference, error) {
	if body == nil {
		return nap.CurrentAVReference{}, errors.New("EFFECT lacks its actual Actor BODY receiver")
	}
	ref, err := body()
	if err != nil {
		return nap.CurrentAVReference{}, err
	}
	tree, root, err := ref.Resolve()
	if err != nil {
		return nap.CurrentAVReference{}, err
	}
	object, err := tree.FindEffectTargetAV(root, target)
	if err != nil || object < 0 {
		return nap.CurrentAVReference{}, err
	}

	return tree.AVReference(object)
}

func observeLiveAnimationEffect(
	body func() (nap.CurrentAVReference, error),
	target string,
	beforeWorld func(animationEffectNode) (bool, error),
	consume func(lsystem.DefinitionTransform) error,
) (bool, error) {
	found, err := animationEffectTarget(body, target)
	if err != nil || found.IsNull() {
		return false, err
	}
	castOpen, castUsed := true, false
	var castFailure error
	defer func() { castOpen = false }()
	admitted, err := beforeWorld(func() (nap.CurrentAVReference, error) {
		if !castOpen {
			return nap.CurrentAVReference{}, errors.New("EFFECT physical cast continuation has ended")
		}
		if castUsed {
			castFailure = errors.New("EFFECT physical cast was replayed")
			return nap.CurrentAVReference{}, castFailure
		}
		castUsed = true
		owner, id, err := found.Resolve()
		if err != nil {
			castFailure = err
			return nap.CurrentAVReference{}, err
		}
		if !owner.IsNode(id) {
			return nap.CurrentAVReference{}, nil
		}
		return found, nil
	})
	castOpen = false
	if castFailure != nil {
		return false, errors.Join(castFailure, err)
	}
	if err != nil || !admitted {
		return false, err
	}
	tree, object, err := found.Resolve()
	if err != nil {
		return false, err
	}
	world, err := tree.World(object)
	if err != nil {
		return false, err
	}
	if err := consume(world); err != nil {
		return false, err
	}
	return true, nil
}

func groundAnimationEffect(world lsystem.DefinitionTransform, height, water float32) lsystem.DefinitionTransform {
	if water > height {
		height = water
	}
	wide := pc24.Add(float64(height), 15)
	spill := float32(wide)
	if float64(world.Translation[2]) <= wide {
		world.Translation[2] = spill
	}
	return world
}
