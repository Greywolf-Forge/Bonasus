//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"slices"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

func (b *entityBinding) engineSelectionFields() *presentation.UnitEntityFields {
	if b == nil {
		return nil
	}
	return &b.unitFields
}
func (s *unitSubRuntime) engineSelectionFields() *presentation.UnitEntityFields {
	if s == nil {
		return nil
	}
	return &s.fields
}
func (f *worldFlagRecord) engineSelectionFields() *presentation.UnitEntityFields {
	if f == nil || f.current == nil {
		return nil
	}
	return f.current.Fields()
}
func (m *ordinaryEffectModel) engineSelectionFields() *presentation.UnitEntityFields {
	if m == nil {
		return nil
	}
	return &m.fields
}
func (m *yieldSymbolOwner) engineSelectionFields() *presentation.UnitEntityFields {
	if m == nil {
		return nil
	}
	return &m.fields
}
func (r *mapSignRecord) engineSelectionFields() *presentation.UnitEntityFields {
	if r == nil {
		return nil
	}
	return &r.physical.fields
}

func (h *services) entitySelectionKey(entity engineSelectionEntity) (unitSelectionKey, error) {
	if h == nil || entity == nil || entity.engineSelectionFields() == nil {
		return unitSelectionKey{}, errors.New("Engine selection lacks its actual host/Entity")
	}
	switch object := entity.(type) {
	case *entityBinding:
		if object.Kind == UnitEntity {
			key := unitSelectionKey{holder: h.entities.bySDK[object.sdk], serial: object.Serial}
			if h.entities.byHolder[key.holder] != object {
				return unitSelectionKey{}, errors.New("Engine selection lost its actual Unit holder")
			}
			return key, nil
		}
		if object.isPlotEntity() {
			for holder, current := range h.entities.byHolder {
				if current == object {
					return unitSelectionKey{holder: holder, serial: object.Serial}, nil
				}
			}
		}
	case *worldFlagRecord:
		visual := h.plots.handles[object.holder]
		if object.host != h || visual == nil || visual.flag != object || visual.Serial != object.state.Serial {
			return unitSelectionKey{}, errors.New("Engine selection changed its physical Flag caller")
		}
		return unitSelectionKey{holder: object.holder, serial: object.state.Serial}, nil
	case *yieldSymbolOwner:
		visual := h.plots.handles[object.holder]
		if object.host != h || visual == nil || visual != object.plot || visual.yield != object || visual.Serial != object.serial {
			return unitSelectionKey{}, errors.New("Engine selection changed its physical Yield caller")
		}
		return unitSelectionKey{holder: object.holder, serial: object.serial}, nil
	case *unitSubRuntime, *ordinaryEffectModel, *mapSignRecord, *cityBillboardRuntime:
		return unitSelectionKey{entity: entity}, nil
	}
	return unitSelectionKey{}, errors.New("Engine selection reached an unowned Entity allocation")
}

func (h *services) selectedEntity(key unitSelectionKey) (engineSelectionEntity, error) {
	if h == nil {
		return nil, errors.New("Engine selection lacks its host")
	}
	if err := key.validate(); err != nil {
		return nil, err
	}
	if key.entity == nil {
		if binding := h.entities.byHolder[key.holder]; binding != nil {
			if binding.Serial != key.serial {
				return nil, errors.New("Engine selection reached a reused native Entity")
			}
			if binding.Kind == UnitEntity {
				return h.unitSelectionBinding(key)
			}
			if binding.isPlotEntity() {
				return binding, nil
			}
			return nil, errors.New("Engine selection lacks this native Entity virtual receiver")
		}
		visual := h.plots.handles[key.holder]
		if visual == nil || visual.Serial != key.serial {
			return nil, errors.New("Engine selection lost its actual plot-visual holder")
		}
		if flag := visual.flag; flag != nil {
			if visual.yield != nil || flag.host != h || flag.holder != key.holder ||
				flag.state.Serial != key.serial || flag.current == nil || flag.current.Retired() {
				return nil, errors.New("Engine selection lost its actual Flag allocation")
			}
			return flag, nil
		}
		if symbol := visual.yield; symbol != nil {
			if symbol.host != h || symbol.plot != visual || symbol.holder != key.holder || symbol.retired {
				return nil, errors.New("Engine selection lost its actual Yield allocation")
			}
			if err := symbol.checkHolder(); err != nil {
				return nil, err
			}
			return symbol, nil
		}
		return nil, errors.New("Engine selection lacks this plot-visual virtual receiver")
	}
	switch object := key.entity.(type) {
	case *unitSubRuntime:
		owner := object.owner
		if owner == nil || owner.host != h || owner.retired || owner.incarnation == 0 || owner.incarnation != h.render.epoch {
			return nil, errors.New("Engine selection lost its physical Sub owner")
		}
		binding := owner.binding
		if err := owner.checkParentBinding(binding); err != nil {
			return nil, err
		}
		if h.entities.byHolder[h.entities.bySDK[binding.sdk]] != binding ||
			(owner.pending != object && !slices.Contains(owner.subs, object)) {
			return nil, errors.New("Engine selection lost its retained Sub allocation")
		}
	case *ordinaryEffectModel:
		if object.retired || !h.ordinaryEffects.ownsSelectionModel(object) {
			return nil, errors.New("Engine selection lost its retained ordinary model")
		}
	case *cityBillboardRuntime:
		if err := h.checkBillboardOwner(object); err != nil {
			return nil, err
		}
	case *mapSignRecord:
		if object.physical.retired || object.query.host != h || object.query.world != object.ref ||
			object.query.owner != object.value.Owner || object.ref.Serial == 0 ||
			object.ref.Session != h.signs.world.Session || object.ref.Generation != h.signs.world.Generation ||
			(h.signs.pendingDestructor != object && !slices.Contains(h.signs.records, object)) {
			return nil, errors.New("Engine selection lost its retained Sign allocation")
		}
	default:
		return nil, errors.New("Engine selection key bypassed its native holder")
	}
	return key.entity, nil
}

func (s *ordinaryEffectSlot) ownsSelectionModel(model *ordinaryEffectModel) bool {
	if s.incomplete != nil && s.incomplete.model == model {
		return true
	}
	if s.owner == nil {
		return false
	}
	owns := func(entry *triggeredEffectEntry) bool {
		if entry == nil || entry.destroyed {
			return false
		}
		instance, ok := entry.value.(*ordinaryEffectInstance)
		return ok && instance != nil && instance.model == model
	}
	if owns(s.owner.retiring) {
		return true
	}
	for _, entry := range s.owner.entries {
		if owns(entry) {
			return true
		}
	}
	return false
}

func (h *services) readEngineSelected(key unitSelectionKey) (bool, error) {
	entity, err := h.selectedEntity(key)
	if err != nil {
		return false, err
	}
	return entity.engineSelectionFields().Flags&0x80 != 0, nil
}

func (h *services) setEngineSelected(p gamecore.Provider, key unitSelectionKey, value, base bool) error {
	entity, err := h.selectedEntity(key)
	if err != nil {
		return err
	}
	if binding, ok := entity.(*entityBinding); ok && binding.Kind == UnitEntity && !base {
		return h.setUnitSelected(p, key, value)
	}
	if flag, ok := entity.(*worldFlagRecord); ok {
		flag.current.Selected(value)
		flag.state.Selected = value
		return nil
	}
	unitSelectedLeaf(entity.engineSelectionFields(), value)
	if binding, ok := entity.(*entityBinding); ok && binding.Kind == UnitEntity {
		binding.Selected = binding.unitFields.Flags&0x80 != 0
	}
	return nil
}

func (h *services) insertEngineSelection(p gamecore.Provider, key unitSelectionKey) (int32, error) {
	if h == nil || !h.enginePresent {
		return 0, errors.New("Engine selection insert lacks constructed Engine")
	}
	return h.engineSelection.insert(key, h.readEngineSelected, func(k unitSelectionKey, value bool) error {
		return h.setEngineSelected(p, k, value, false)
	})
}
func (h *services) removeEngineSelection(p gamecore.Provider, key unitSelectionKey, base bool) (int32, error) {
	if h == nil || !h.enginePresent {
		return 0, errors.New("Engine selection remove lacks constructed Engine")
	}
	return h.engineSelection.remove(key, h.readEngineSelected, func(k unitSelectionKey, value bool) error {
		return h.setEngineSelected(p, k, value, base)
	})
}

func (h *services) withdrawSelectedEntity(entity engineSelectionEntity) error {
	key, err := h.entitySelectionKey(entity)
	if err != nil {
		return err
	}
	_, err = h.removeEngineSelection(gamecore.Provider{}, key, true)
	return err
}
