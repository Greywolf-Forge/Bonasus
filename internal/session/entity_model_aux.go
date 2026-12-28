//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type entityAuxModel interface {
	presentation.EntitySpatialModel
	entityModelCutRecords() *nap.PlotCutRegistration
}

type entityModelAux struct {
	models   []entityAuxModel
	derived  *entityModelAuxDerived
	cutTrees bool
	stats    *[2]uint32
}
type entityModelAuxDerived struct{}

func newEntityModelAux(readCutTrees func() (bool, error)) (*entityModelAux, error) {
	owner := &entityModelAux{}
	if readCutTrees == nil {
		return nil, errors.New("A4 constructor lacks its active CONFIG receiver")
	}
	enabled, err := readCutTrees()
	if err != nil {
		return nil, err
	}
	owner.cutTrees = enabled
	owner.stats = new([2]uint32)
	return owner, nil
}

func (h *services) startEntityModelAux() error {
	if h.render.modelAux != nil {
		return errors.New("WORLD already owns its A4 model list")
	}
	owner, err := newEntityModelAux(func() (bool, error) {

		if h.catalog == nil {
			return false, errors.New("WORLD A4 construction lacks mounted application CONFIG")
		}
		return h.catalog.CutTrees(), nil
	})
	if err != nil {
		return err
	}
	h.render.modelAux = owner
	return nil
}

func (a *entityModelAux) register(model entityAuxModel) (bool, error) {
	if model == nil {
		return false, errors.New("A4 registration has no physical model")
	}

	if model.entityModelCutRecords() == nil {
		return false, nil
	}
	if a == nil {
		return false, errors.New("A4 registration lost its physical owner")
	}
	for _, current := range a.models {
		if current == model {
			return false, nil
		}
	}
	a.models = append(a.models, model)
	return false, a.rebuild(model)
}
func (a *entityModelAux) remove(model entityAuxModel) (bool, error) {
	if a == nil || model == nil {
		return false, errors.New("A4 removal lacks its physical owner/model")
	}
	first := -1
	for i, current := range a.models {
		if current == model {
			first = i
			break
		}
	}
	if first < 0 {
		return false, nil
	}
	write := first
	for read := first + 1; read < len(a.models); read++ {
		if a.models[read] != model {
			a.models[write] = a.models[read]
			write++
		}
	}
	clear(a.models[write:])
	a.models = a.models[:write]
	return false, a.rebuild(model)
}
func (a *entityModelAux) rebuild(model entityAuxModel) error {
	return &nap.UnsupportedCurrent{Operation: "model list changed before region update was available"}
}

func (a *entityModelAux) refresh(model entityAuxModel) error {
	if model == nil {
		return errors.New("A4 refresh has no physical model")
	}
	if model.entityModelCutRecords() == nil {
		_, err := a.remove(model)
		return err
	}
	sourceAL, err := a.register(model)
	if err != nil {
		return err
	}
	if !sourceAL {
		return a.rebuild(model)
	}
	return nil
}

func (a *entityModelAux) retire() error {
	if a == nil {
		return nil
	}
	if a.derived != nil {
		return &nap.UnsupportedCurrent{Operation: "Engine+A4 derived+10 requires its actual destructor"}
	}
	a.stats = nil
	clear(a.models)
	a.models = nil
	return nil
}

func (h *services) registerEntityModelAux(entry *presentation.EntitySpatialEntry) error {
	if h.render.modelAux == nil {
		return errors.New("WORLD has no constructed Engine+A4")
	}
	model, ok := entry.Model().(entityAuxModel)
	if !ok {
		return &nap.UnsupportedCurrent{Operation: "spatial model lacks its actual common+2C receiver"}
	}
	_, err := h.render.modelAux.register(model)
	return err
}
func (h *services) removeEntityModelAux(entry *presentation.EntitySpatialEntry) error {
	if h.render.modelAux == nil {
		return errors.New("retained WORLD has no Engine+A4")
	}
	model, ok := entry.Model().(entityAuxModel)
	if !ok {
		return &nap.UnsupportedCurrent{Operation: "spatial model lacks its actual common+2C receiver"}
	}
	_, err := h.render.modelAux.remove(model)
	return err
}
