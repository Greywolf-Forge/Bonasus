// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

type PrivateSceneTargetAlpha struct {
	accumulator, saved nap.CurrentAlphaAccumulatorSlot
	initialized        bool
	targetCleared      bool
	savedReleased      bool
}

func NewPrivateSceneTargetAlpha() *PrivateSceneTargetAlpha {
	return &PrivateSceneTargetAlpha{initialized: true}
}

func (a *PrivateSceneTargetAlpha) live() error {
	if a == nil || !a.initialized || a.targetCleared || a.savedReleased {
		return errors.New("private target accumulator owner is unavailable")
	}
	return nil
}

func (a *PrivateSceneTargetAlpha) ConstructAccumulator(process *nap.EffectIssuer) error {
	if err := a.live(); err != nil {
		return err
	}
	if !a.accumulator.Borrow().IsNull() {
		return errors.New("private target accumulator constructor repeated")
	}
	ref, err := process.NewCurrentAlphaAccumulator()
	if err != nil {
		return err
	}
	return a.accumulator.Set(ref)
}

func (a *PrivateSceneTargetAlpha) Accumulator() (nap.CurrentAlphaAccumulatorReference, error) {
	if err := a.live(); err != nil {
		return nap.CurrentAlphaAccumulatorReference{}, err
	}
	return a.accumulator.Borrow(), nil
}

func (a *PrivateSceneTargetAlpha) SaveInstalled(installed nap.CurrentAlphaAccumulatorReference) error {
	if err := a.live(); err != nil {
		return err
	}
	return a.saved.Set(installed)
}

func (a *PrivateSceneTargetAlpha) Saved() (nap.CurrentAlphaAccumulatorReference, error) {
	if err := a.live(); err != nil {
		return nap.CurrentAlphaAccumulatorReference{}, err
	}
	return a.saved.Borrow(), nil
}

func (a *PrivateSceneTargetAlpha) ReleaseAccumulator() error {
	if a == nil || !a.initialized {
		return errors.New("private target accumulator owner is unavailable")
	}
	if a.targetCleared {
		return nil
	}
	if err := a.accumulator.Clear(); err != nil {
		return err
	}
	a.targetCleared = true
	return nil
}

func (a *PrivateSceneTargetAlpha) ReleaseSaved() error {
	if a == nil || !a.initialized || !a.targetCleared {
		return errors.New("private target saved member retired before target prefix")
	}
	if a.savedReleased {
		return nil
	}
	if err := a.saved.Release(); err != nil {
		return err
	}
	a.savedReleased = true
	return nil
}

type PrivateSceneTargetFrameRenderer interface {
	WithPrivateSceneTargetFrame(PrivateSceneTarget, func(nap.CurrentAlphaAccumulatorReference, bool) error) error
}
