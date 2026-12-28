//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "interface_entity_query.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

type interfaceEntityPickCandidate struct {
	identity  interfaceEntityIdentity
	tree      *nap.CurrentTree
	root      func() (int, error)
	secondary func() (int, error)
	priority  int32
}

func interfaceEntityPickRay(sample GroundHover) (nap.CurrentEntityPickRay, bool, error) {
	frame := sample.View.Perspective
	if frame == nil || sample.View.Landscape == nil {
		return nap.CurrentEntityPickRay{}, false, errors.New("entity query lacks the actual applied camera/Landscape")
	}
	if frame.Width <= 0 || frame.Height <= 0 {
		return nap.CurrentEntityPickRay{}, false, nil
	}
	if uint64(frame.Width) > math.MaxInt32 || uint64(frame.Height) > math.MaxInt32 ||
		sample.X < math.MinInt32 || sample.X > math.MaxInt32 || sample.Y < math.MinInt32 || sample.Y > math.MaxInt32 {
		return nap.CurrentEntityPickRay{}, false, errors.New("entity camera input exceeds the current positive LONG render extent/POINT ABI")
	}

	word := func(v uint32) float64 {
		value := float64(int32(v))
		if int32(v) < 0 {
			value = pc24.Add(value, 4294967296)
		}
		return value
	}
	x, y := word(uint32(sample.X)), word(uint32(sample.Y))
	u := float32(pc24.Div(x, word(uint32(frame.Width))))
	v := float32(pc24.Sub(1, pc24.Div(y, word(uint32(frame.Height)))))
	if u > 1 || u < 0 || v > 1 || v < 0 {
		return nap.CurrentEntityPickRay{}, false, nil
	}
	eye, direction := frame.PickRay(x, y)
	return nap.CurrentEntityPickRay{Origin: eye, Direction: direction}, true, nil
}

func (h *services) entityPickRequestCurrent(p gamecore.Provider, request *interfaceEntityQueryRequest) error {
	if err := Check(p); err != nil {
		return err
	}
	if request == nil || request.finished || request.host != h || h.pointer.entityQueryPending != request ||
		activeClient.Load().host != h {
		return errors.New("entity query lost its actual pending SDK call")
	}
	world, err := h.currentEntitySpatial()
	if err != nil {
		return err
	}
	if world != request.world {
		return errors.New("entity query changed its physical WORLD owner")
	}
	return nil
}

func (h *services) receiveEntityHoverQuery(p gamecore.Provider, request *interfaceEntityQueryRequest) (interfaceEntityQueryResult, error) {
	result := interfaceEntityQueryResult{request: request}
	if err := h.entityPickRequestCurrent(p, request); err != nil {
		return result, err
	}
	ray, available, err := interfaceEntityPickRay(request.sample)
	if err != nil {
		return result, err
	}
	if !available {
		result.status = interfaceEntityQueryMiss
		return result, nil
	}
	relief, ok := h.landscape.(*terrain.Relief)
	if !ok || relief == nil || request.sample.View.Landscape != relief {
		return result, errors.New("entity query changed its actual Landscape allocation")
	}
	ray.Origin, err = relief.CorrectEntityPickRay(ray.Origin, ray.Direction, func(axis int) (bool, error) {
		if err := h.entityPickRequestCurrent(p, request); err != nil {
			return false, err
		}
		wrap, err := h.currentMapWrap(p, axis)
		if err != nil {
			return false, err
		}
		return wrap, h.entityPickRequestCurrent(p, request)
	})
	if err != nil {
		return result, err
	}
	identity, hit, err := walkInterfaceEntityCandidates(request.world, ray, func(entry *presentation.EntitySpatialEntry) (*interfaceEntityPickCandidate, error) {
		if err := h.entityPickRequestCurrent(p, request); err != nil {
			return nil, err
		}
		candidate, err := h.prepareInterfaceEntityCandidate(p, entry)
		if err != nil {
			return nil, err
		}
		return candidate, h.entityPickRequestCurrent(p, request)
	})
	if err != nil {
		return result, err
	}
	if err := h.entityPickRequestCurrent(p, request); err != nil {
		return result, err
	}
	result.status = interfaceEntityQueryMiss
	if hit {
		result.status, result.entity = interfaceEntityQueryHit, identity
	}
	return result, nil
}

func walkInterfaceEntityCandidates(world *presentation.EntitySpatialOwner, ray nap.CurrentEntityPickRay, prepare func(*presentation.EntitySpatialEntry) (*interfaceEntityPickCandidate, error)) (interfaceEntityIdentity, bool, error) {
	var winner *interfaceEntityPickCandidate
	var distance float32
	if world == nil || prepare == nil {
		return interfaceEntityIdentity{}, false, errors.New("entity pick lacks its retained range/receivers")
	}
	for index := 0; index < world.SelectedCount(); index++ {
		entry, err := world.SelectedAt(index)
		if err != nil {
			return interfaceEntityIdentity{}, false, err
		}
		candidate, err := prepare(entry)
		if err != nil {
			return interfaceEntityIdentity{}, false, fmt.Errorf("entity query occurrence%d: %w", index, err)
		}
		if candidate == nil {
			continue
		}
		if candidate.tree == nil || candidate.root == nil || candidate.identity.alternatives() != 1 {
			return interfaceEntityIdentity{}, false, errors.New("eligible entity lacks its actual root/identity")
		}
		root, err := candidate.root()
		if err != nil {
			return interfaceEntityIdentity{}, false, err
		}
		if root >= 0 {
			if err = candidate.tree.UpdateEntityPickRootBound(root); err != nil {
				return interfaceEntityIdentity{}, false, err
			}
		}
		root, err = candidate.root()
		if err != nil {
			return interfaceEntityIdentity{}, false, err
		}
		if root < 0 {
			continue
		}
		hit, err := candidate.tree.PickEntityPrimaryBounds(root, ray)
		if err != nil {
			return interfaceEntityIdentity{}, false, err
		}
		if !hit {
			continue
		}
		if candidate.secondary != nil {
			secondary, err := candidate.secondary()
			if err != nil {
				return interfaceEntityIdentity{}, false, err
			}
			if secondary >= 0 {
				secondary, err = candidate.secondary()
				if err != nil {
					return interfaceEntityIdentity{}, false, err
				}
				if secondary < 0 {
					continue
				}
				hit, err = candidate.tree.PickEntitySecondary(secondary, ray)
				if err != nil {
					return interfaceEntityIdentity{}, false, err
				}
				if !hit {
					continue
				}
			}
		}
		current, err := candidate.tree.EntityPickRootDistance(root, ray)
		if err != nil {
			return interfaceEntityIdentity{}, false, err
		}
		if winner == nil || candidate.priority > winner.priority || candidate.priority == winner.priority && current < distance {
			winner, distance = candidate, current
		}
	}
	if winner == nil {
		return interfaceEntityIdentity{}, false, nil
	}
	return winner.identity, true, nil
}

func (h *services) entityPickVisible(p gamecore.Provider, ready func() (bool, error)) (bool, error) {
	visible, err := ready()
	if err != nil || visible {
		return visible, err
	}
	var value C.int32_t
	var failure C.x5_failure
	if C.x5_entity_pick_debug(p.Handle, p.Base, &value, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	return value != 0, Check(p)
}

func (h *services) prepareInterfaceEntityCandidate(p gamecore.Provider, entry *presentation.EntitySpatialEntry) (*interfaceEntityPickCandidate, error) {
	if entry == nil {
		return nil, errors.New("entity query has no physical descriptor")
	}
	model := entry.Model()
	if model == nil {
		return nil, nil
	}
	calls := unitSpatialPoseCalls{host: h, provider: p}
	switch model := model.(type) {
	case *worldFlagRecord:
		if err := calls.flag(model); err != nil {
			return nil, err
		}
		if entry != model.spatial {
			return nil, errors.New("entity pick Flag has a different physical descriptor")
		}
		visible, err := h.entityPickVisible(p, func() (bool, error) { return model.ready(p) })
		if err != nil || !visible {
			return nil, err
		}

		return &interfaceEntityPickCandidate{identity: interfaceEntityIdentity{flag: model}, tree: model.current.Tree(), root: model.current.Root, secondary: model.current.GlowRoot, priority: 3}, nil
	case *unitSubRuntime:
		_, runtime, sub, call, err := calls.physical(model)
		if err != nil {
			return nil, err
		}
		if sub != model || entry != sub.spatial {
			return nil, errors.New("entity pick Sub has a different physical descriptor")
		}
		visible, err := h.entityPickVisible(p, sub.SpatialReady)
		if err != nil || !visible {
			return nil, err
		}
		var allowed C.int32_t
		var failure C.x5_failure
		if C.x5_entity_pick_unit_allowed(p.Handle, p.Base, call.queries.owner(), &allowed, &failure) == 0 {
			return nil, errors.New(C.GoString(&failure.text[0]))
		}
		if err = call.queries.check(); err != nil {
			return nil, err
		}
		if allowed == 0 {
			return nil, nil
		}
		return &interfaceEntityPickCandidate{identity: interfaceEntityIdentity{sub: sub}, tree: runtime.tree, root: func() (int, error) { return sub.root, nil }, priority: 4}, nil
	case *entityBinding:
		switch model.Kind {
		case UnitEntity, PlotParentEntity, PlotGroundEntity:
		default:
			return nil, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("entity query lacks physical CURRENT eligibility/root receivers for binding kind %d", model.Kind)}
		}
		if model.unitSpatialHost != h || model.unitSpatial != entry {
			return nil, errors.New("entity pick binding has a different physical descriptor")
		}
		if _, err := currentUnitSpatialOwner(h, model.unitSpatialOwner); err != nil {
			return nil, err
		}
		_, err := h.entityPickVisible(p, model.SpatialReady)
		return nil, err
	case *yieldSymbolOwner:
		if err := calls.yield(model); err != nil {
			return nil, err
		}
		if model.spatial != entry {
			return nil, errors.New("entity pick yield has a different physical descriptor")
		}
		_, err := h.entityPickVisible(p, model.SpatialReady)
		return nil, err
	case *mapSignRecord:
		if err := calls.sign(model); err != nil {
			return nil, err
		}
		if model.physical.spatial != entry {
			return nil, errors.New("entity pick Sign has a different physical descriptor")
		}
		_, err := h.entityPickVisible(p, model.SpatialReady)

		return nil, err
	case *ordinaryEffectModel:
		if err := calls.ordinary(model); err != nil {
			return nil, err
		}
		if model.spatial != entry {
			return nil, errors.New("entity pick effect has a different physical descriptor")
		}
		_, err := h.entityPickVisible(p, model.SpatialReady)
		return nil, err
	default:
		return nil, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("entity query lacks actual eligibility/root receivers for %T", model)}
	}
}
