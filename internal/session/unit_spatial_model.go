//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func residentUnitModel(model presentation.EntitySpatialModel) bool {
	switch m := model.(type) {
	case *entityBinding:
		return m != nil && m.Kind == UnitEntity
	case *unitSubRuntime, *worldFlagRecord:
		return true
	}
	return false
}

func currentUnitSpatialOwner(h *services, owner *presentation.EntitySpatialOwner) (*presentation.EntitySpatialOwner, error) {
	current, err := h.currentEntitySpatial()
	if err != nil {
		return nil, err
	}
	if owner != current {
		return nil, errors.New("Unit spatial entry belongs to another WORLD owner")
	}
	return current, nil
}

func (binding *entityBinding) SpatialVisible() (bool, error) {
	if binding == nil {
		return false, errors.New("missing physical Unit Parent")
	}
	if binding.Kind == CityEntity {
		return binding.citySpatialVisible()
	}
	if _, err := currentUnitSpatialOwner(binding.unitSpatialHost, binding.unitSpatialOwner); err != nil {
		return false, err
	}
	if binding.isPlotEntity() {
		if binding.plotCurrent == nil {
			return false, errors.New("Plot spatial predicate lost its physical BODY owner")
		}
		return binding.unitSpatialHost.render.mask.Shows(presentation.RenderMask(0x128)), nil
	}
	return binding.unitSpatialHost.render.mask.Shows(presentation.RenderMask(0x1008)), nil
}
func (binding *entityBinding) SpatialFlags() uint32 { return binding.unitFields.Flags }
func (binding *entityBinding) SpatialRootPresent() bool {
	if binding.isPlotEntity() {
		ref, err := binding.plotEntityRoot()
		return err == nil && !ref.IsNull()
	}
	if binding.Kind == CityEntity {
		return binding.cityCurrent != nil && !binding.cityCurrent.model.owner.Borrow().IsNull()
	}
	return binding.UnitBody != nil && binding.UnitBody.runtime != nil && binding.UnitBody.runtime.tree != nil && binding.UnitBody.runtime.parentRoot >= 0
}
func (binding *entityBinding) SpatialReady() (bool, error) {
	if binding != nil && binding.Kind == CityEntity {
		return binding.citySpatialReady()
	}
	return unitSpatialReady(&binding.unitFields, binding.unitSpatialHost.readSpatialVisibilityDD)
}

func (sub *unitSubRuntime) SpatialVisible() (bool, error) {
	if sub == nil || sub.owner == nil {
		return false, errors.New("missing physical Unit Sub")
	}
	h := sub.owner.host
	if _, err := currentUnitSpatialOwner(h, sub.spatialOwner); err != nil {
		return false, err
	}
	if !h.render.mask.Shows(presentation.RenderUnitFigures) {
		return false, nil
	}
	if h.cityScreen {
		return false, nil
	}
	return !h.bareMapMode(), nil
}
func (sub *unitSubRuntime) SpatialFlags() uint32 { return sub.fields.Flags }
func (sub *unitSubRuntime) SpatialRootPresent() bool {
	return sub.owner != nil && sub.owner.tree != nil && sub.root >= 0
}
func (sub *unitSubRuntime) SpatialReady() (bool, error) {
	return unitSpatialReady(&sub.fields, func() (byte, error) {
		if sub.owner == nil {
			return 0, errors.New("Unit Sub v54 lacks its physical owner")
		}
		return sub.owner.host.readSpatialVisibilityDD()
	})
}

func (h *services) readSpatialVisibilityDD() (byte, error) {
	if h == nil || !h.unitFrame.initialized {
		return 0, &nap.UnsupportedCurrent{Operation: "model v54 reached unconstructed Engine+DD visibility policy"}
	}
	return h.unitFrame.spatialVisibilityDD, nil
}

var _ presentation.EntitySpatialModel = (*entityBinding)(nil)
var _ presentation.EntitySpatialModel = (*unitSubRuntime)(nil)
