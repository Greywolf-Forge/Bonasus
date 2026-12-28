//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type interfaceEntityIdentity struct {
	entity    *entityBinding
	sub       *unitSubRuntime
	flag      *worldFlagRecord
	ordinary  *ordinaryEffectModel
	yield     *yieldSymbolOwner
	sign      *mapSignRecord
	billboard *cityBillboardRuntime
}

func (v interfaceEntityIdentity) alternatives() int {
	count := 0
	if v.entity != nil {
		count++
	}
	if v.sub != nil {
		count++
	}
	if v.flag != nil {
		count++
	}
	if v.ordinary != nil {
		count++
	}
	if v.yield != nil {
		count++
	}
	if v.sign != nil {
		count++
	}
	if v.billboard != nil {
		count++
	}
	return count
}

func (h *services) currentHoveredEntity() (interfaceEntityIdentity, error) {
	if h == nil || h.closed {
		return interfaceEntityIdentity{}, errors.New("Interface+10C read lacks its live SDK owner")
	}
	return h.pointer.entityHover.Current()
}

func (h *services) changeHoveredEntity(next interfaceEntityIdentity) error {
	if h == nil || h.closed || next.alternatives() > 1 {
		return errors.New("Interface+10C write lacks one actual Entity alternative")
	}
	changed, err := h.pointer.entityHover.Change(next)
	if err == nil && changed {
		h.setDirty(16, true)
	}
	return err
}

func (h *services) clearHoveredEntity() error {
	return h.changeHoveredEntity(interfaceEntityIdentity{})
}

func (h *services) clearHoveredEntityIf(entity interfaceEntityIdentity) error {
	if h == nil || h.closed || entity.alternatives() != 1 {
		return errors.New("Interface+10C terminal clear lacks its actual Entity")
	}
	changed, err := h.pointer.entityHover.ClearIf(entity)
	if err == nil && changed {
		h.setDirty(16, true)
	}
	return err
}

func (h *services) clearLoadingHoveredEntity() error {
	if h == nil || h.closed {
		return errors.New("Interface+10C loading clear lacks its live SDK owner")
	}
	return h.pointer.entityHover.ClearForLoading()
}

type interfaceEntityQueryRequest struct {
	finished bool
	host     *services
	world    *presentation.EntitySpatialOwner
	sample   GroundHover
}

type interfaceEntityQueryStatus uint8

const (
	interfaceEntityQueryIncomplete interfaceEntityQueryStatus = iota
	interfaceEntityQueryHit
	interfaceEntityQueryMiss
)

type interfaceEntityQueryResult struct {
	request *interfaceEntityQueryRequest
	status  interfaceEntityQueryStatus
	entity  interfaceEntityIdentity
}

func (h *services) applyEntityHoverQuery(p gamecore.Provider, sample *GroundHover) error {
	if err := Check(p); err != nil {
		return err
	}

	if activeClient.Load().host != h || sample == nil || sample.Widget != nil {
		return errors.New("Interface entity query lacks its reached SDK pointer call")
	}
	if _, err := h.currentHoveredEntity(); err != nil {
		return err
	}
	world, err := h.currentEntitySpatial()
	if err != nil {
		return err
	}
	if h.pointer.entityQueryPending != nil {
		return errors.New("Interface entity query reentered its pending source call")
	}
	request := &interfaceEntityQueryRequest{host: h, world: world, sample: *sample}
	h.pointer.entityQueryPending = request
	defer func() { h.pointer.entityQueryPending = nil }()
	result, err := h.receiveEntityHoverQuery(p, request)
	if err != nil {
		return err
	}
	if err := Check(p); err != nil {
		return err
	}
	if activeClient.Load().host != h {
		return errors.New("Interface entity query changed its SDK owner before reply")
	}
	return h.acceptEntityHoverQuery(request, result)
}

func (h *services) acceptEntityHoverQuery(request *interfaceEntityQueryRequest, result interfaceEntityQueryResult) error {
	world, err := h.currentEntitySpatial()
	if err != nil {
		return err
	}
	if request == nil || request.finished || h.pointer.entityQueryPending != request ||
		request.host != h || request.world != world || result.request != request {
		return errors.New("Interface+10C received a foreign query/call/WORLD")
	}
	switch result.status {
	case interfaceEntityQueryMiss:
		if result.entity != (interfaceEntityIdentity{}) {
			return errors.New("Interface entity miss carries a positive Entity")
		}
	case interfaceEntityQueryHit:
		if err := h.validateHoveredEntityResult(result.entity); err != nil {
			return err
		}
	default:
		return errors.New("Interface+10C requires an actual completed entity hit or miss")
	}
	if err := h.changeHoveredEntity(result.entity); err != nil {
		return err
	}
	request.finished = true
	return nil
}

func (h *services) validateHoveredEntityResult(entity interfaceEntityIdentity) error {
	if entity.alternatives() != 1 {
		return errors.New("Interface entity hit lacks one actual allocation")
	}
	if b := entity.entity; b != nil {
		if (b.Kind != UnitEntity && b.Kind != CityEntity) || b.sdk == 0 ||
			h.entities.byHolder[h.entities.bySDK[b.sdk]] != b {
			return errors.New("Interface entity hit lost its actual Unit/City binding")
		}
		return nil
	}
	if entity.sub != nil {
		_, err := h.hoveredUnitBinding(entity)
		return err
	}
	if flag := entity.flag; flag != nil {
		if flag.pooled || flag.activeIndex < 0 || flag.activeIndex >= len(h.plots.activeFlags) {
			return errors.New("Interface entity hit is outside its actual active Flag range")
		}
		holder := h.plots.handles[h.plots.activeFlags[flag.activeIndex]]
		if holder == nil || holder.flag != flag {
			return errors.New("Interface entity hit lost its actual Flag allocation")
		}
		return nil
	}
	return &nap.UnsupportedCurrent{Operation: "Interface entity query requires its actual supported family/root receiver"}
}

func (h *services) hoveredUnitBinding(value interfaceEntityIdentity) (*entityBinding, error) {
	if value.alternatives() > 1 {
		return nil, errors.New("hovered Entity has competing physical alternatives")
	}
	if sub := value.sub; sub != nil {
		runtime := sub.owner
		if runtime == nil || runtime.host != h || runtime.retired || runtime.retiring ||
			runtime.incarnation != h.render.epoch || sub.ordinal < 0 || sub.ordinal >= len(runtime.subs) ||
			runtime.subs[sub.ordinal] != sub || runtime.binding == nil {
			return nil, errors.New("hovered Unit Sub lost its actual allocation")
		}
		binding := runtime.binding
		if binding.Kind != UnitEntity || binding.sdk == 0 || binding.UnitBody == nil ||
			binding.UnitBody.runtime != runtime || h.entities.byHolder[h.entities.bySDK[binding.sdk]] != binding {
			return nil, errors.New("hovered Unit Sub lost its actual SDK parent")
		}
		return binding, nil
	}
	if binding := value.entity; binding != nil && binding.Kind == UnitEntity {
		if binding.sdk == 0 || h.entities.byHolder[h.entities.bySDK[binding.sdk]] != binding {
			return nil, errors.New("hovered Unit Entity lost its actual SDK allocation")
		}
		return binding, nil
	}
	return nil, nil
}
