//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

type entityRenderClassProcess struct {
	common     int32
	unitParent int32
	city       int32
}

var entityRenderClassWords = entityRenderClassProcess{common: 31, unitParent: 21, city: 16}

func (binding *entityBinding) cityCommonDispatch() bool {
	return binding != nil && binding.Kind == CityEntity && binding.cityCurrent != nil &&
		binding.cityCurrent.commonTerminalStep != 0
}

func (binding *entityBinding) SpatialRenderClass() int32 {
	if binding.cityCommonDispatch() {
		return entityRenderClassWords.common
	}
	if binding.isPlotEntity() {
		return binding.plotRenderClass
	}
	if binding != nil && binding.Kind == CityEntity {
		return entityRenderClassWords.city
	}
	return entityRenderClassWords.unitParent
}
func (binding *entityBinding) SetSpatialRenderClass(value int32) {
	if binding.cityCommonDispatch() {
		entityRenderClassWords.common = value
		return
	}
	if binding.isPlotEntity() {
		binding.plotRenderClass = value
		return
	}
	if binding != nil && binding.Kind == CityEntity {
		entityRenderClassWords.city = value
		return
	}
	entityRenderClassWords.unitParent = value
}
func (*entityBinding) SpatialRenderPriority(gamecore.Provider) (int32, error) { return 0, nil }

func (sub *unitSubRuntime) SpatialRenderClass() int32         { return int32(sub.renderClass) }
func (sub *unitSubRuntime) SetSpatialRenderClass(value int32) { sub.renderClass = int(value) }

func (sub *unitSubRuntime) sourceRenderPriority(read func(kind, group int32) (int32, error)) (int32, error) {
	if sub == nil {
		return 0, errors.New("render priority lacks its physical Unit Sub")
	}
	group := sub.meshGroup
	kind := sub.sourceKind
	if int(int32(group)) != group {
		return 0, errors.New("Unit mesh-group type exceeds the SDK int32 operand")
	}
	if read == nil {
		return 0, errors.New("Unit render priority lacks its reached SDK receiver")
	}
	return read(kind, int32(group))
}

func (sub *unitSubRuntime) SpatialRenderPriority(p gamecore.Provider) (int32, error) {
	if sub == nil || sub.owner == nil || sub.owner.binding == nil {
		return 0, errors.New("Unit render priority lost its physical Parent")
	}
	owner := sub.owner
	q := unitSubQueries{provider: p, host: owner.host, binding: owner.binding,
		body: owner.binding.UnitBody, ordinal: sub.ordinal, sub: sub}
	return sub.sourceRenderPriority(q.renderPriority)
}
