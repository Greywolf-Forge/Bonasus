// SPDX-License-Identifier: MIT
package nap

import "errors"

func (r CurrentAVReference) ReadWorldBoundComponent(component int) (float32, error) {
	if err := r.live(); err != nil {
		return 0, err
	}
	if r.node.effectLifetime == nil {
		return 0, unsupportedCurrent("WorldBound read lacks its actual AV allocation")
	}
	if component >= 0 && component < 3 {
		return r.node.bound.Center[component], nil
	}
	if component == 3 {
		return r.node.bound.Radius, nil
	}
	return 0, errors.New("WorldBound read has no such component")
}

func (r CurrentAVReference) StoreWorldBoundComponent(component int, value float32) error {
	if err := r.live(); err != nil {
		return err
	}
	if r.node.effectLifetime == nil {
		return unsupportedCurrent("WorldBound store lacks its actual AV allocation")
	}
	if component >= 0 && component < 3 {
		r.node.bound.Center[component] = value
		return nil
	}
	if component == 3 {
		r.node.bound.Radius = value
		return nil
	}
	return errors.New("WorldBound store has no such component")
}
