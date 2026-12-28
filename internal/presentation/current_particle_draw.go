// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

func CurrentParticleDrawObject(tree *nap.CurrentTree, view nap.CurrentView, object int) (*CityParticleView, error) {
	if tree == nil || view.Import < 0 || view.Root < 0 {
		return nil, errors.New("CURRENT particle draw lacks its tree/view")
	}
	origin, exists := tree.ImportAt(view.Import)
	if !exists {
		return nil, errors.New("CURRENT particle draw import is outside its tree")
	}
	if origin == nil || origin.Tree() != tree {
		return nil, errors.New("CURRENT particle draw import has a foreign tree")
	}
	actualView, err := origin.View(view.Root, view.Space)
	if err != nil {
		return nil, err
	}
	if actualView.Import != view.Import || !tree.VisibleFrom(actualView.Root, object) {
		return nil, errors.New("CURRENT particle draw object is outside its reached view")
	}
	occurrence, err := origin.ObjectOccurrence(object)
	if err != nil {
		return nil, err
	}
	runtime, ok := origin.Runtime().(*ParticleInstance)
	if !ok || runtime == nil || runtime.currentImport != origin {
		return nil, errors.New("CURRENT particle draw lacks its bound presentation runtime")
	}
	index, ok := runtime.byOccurrence[occurrence]
	if !ok || index < 0 || index >= len(runtime.particles) || index >= len(runtime.systems) {
		return nil, errors.New("CURRENT particle draw occurrence is outside its runtime")
	}
	particle := &runtime.particles[index]
	if particle.parent != runtime || particle.Current != &runtime.systems[index] || particle.Template == nil || particle.Template.Occurrence != occurrence {
		return nil, errors.New("CURRENT particle draw receiver has a foreign occurrence/bank")
	}
	return particle, nil
}
