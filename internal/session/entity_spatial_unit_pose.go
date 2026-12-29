//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type unitSpatialPoseCalls struct {
	host     *services
	provider gamecore.Provider
}

func (c unitSpatialPoseCalls) flags(m presentation.EntitySpatialModel) uint32 {
	return m.SpatialFlags()
}

func (c unitSpatialPoseCalls) physical(m presentation.EntitySpatialModel) (*presentation.UnitEntityFields, *unitBodyRuntime, *unitSubRuntime, unitSubCall, error) {
	var binding *entityBinding
	var sub *unitSubRuntime
	switch value := m.(type) {
	case *entityBinding:
		binding = value
	case *unitSubRuntime:
		sub = value
		if sub != nil && sub.owner != nil {
			binding = sub.owner.binding
		}
	default:
		return nil, nil, nil, unitSubCall{}, &nap.UnsupportedCurrent{Operation: "reached spatial model lacks its typed live callback receiver"}
	}
	if binding == nil || binding.UnitBody == nil || binding.UnitBody.runtime == nil {
		return nil, nil, nil, unitSubCall{}, errors.New("spatial model lost its physical UnitBody")
	}
	runtime := binding.UnitBody.runtime
	call := unitSubCall{queries: c.host.unitFrameQueries(c.provider, binding, sub)}
	if err := call.queries.check(); err != nil {
		return nil, nil, nil, call, err
	}
	if runtime.host != c.host || runtime.retired || runtime.retiring {
		return nil, nil, nil, call, errors.New("spatial Unit callback reached a retired or foreign owner")
	}
	fields := &binding.unitFields
	if sub != nil {
		if sub.owner != runtime {
			return nil, nil, nil, call, errors.New("spatial Sub changed its physical Parent")
		}
		fields = &sub.fields
	}
	return fields, runtime, sub, call, nil
}

func (c unitSpatialPoseCalls) ordinary(model *ordinaryEffectModel) error {
	if model == nil || model.retired || model.retiring {
		return errors.New("spatial ordinary callback reached a retired physical model")
	}
	owner, err := c.host.currentEntitySpatial()
	if err != nil {
		return err
	}
	if model.spatialOwner != owner {
		return errors.New("spatial ordinary callback reached a foreign WORLD owner")
	}
	return nil
}

func (c unitSpatialPoseCalls) poseTime(m presentation.EntitySpatialModel, delta float32) error {
	if sign, ok := m.(*mapSignRecord); ok {
		if err := c.sign(sign); err != nil {
			return err
		}
		return sign.physical.failed(sign.physical.fields.AdvancePose(delta))
	}
	if y, ok := m.(*yieldSymbolOwner); ok {
		if err := c.yield(y); err != nil {
			return err
		}
		return y.failed("unit pose time", y.fields.AdvancePose(delta))
	}
	if b, ok := m.(*entityBinding); ok && b.isPlotEntity() {
		if _, err := c.host.sourcePlotEntity(c.provider, b); err != nil {
			return err
		}
		if err := b.requirePlotContinuation(); err != nil {
			return err
		}
		return b.unitFields.AdvancePose(delta)
	}
	if f, ok := m.(*worldFlagRecord); ok {
		if err := c.flag(f); err != nil {
			return err
		}
		return f.failed("unit pose time", f.current.Fields().AdvancePose(delta))
	}
	if model, ok := m.(*ordinaryEffectModel); ok {
		if err := c.ordinary(model); err != nil {
			return err
		}
		return model.fields.AdvancePose(delta)
	}
	fields, _, _, _, err := c.physical(m)
	if err != nil {
		return err
	}
	return fields.AdvancePose(delta)
}
func (c unitSpatialPoseCalls) pose(m presentation.EntitySpatialModel) error {
	if sign, ok := m.(*mapSignRecord); ok {
		if err := c.sign(sign); err != nil {
			return err
		}
		return sign.posePhysical()
	}
	if y, ok := m.(*yieldSymbolOwner); ok {
		if err := c.yield(y); err != nil {
			return err
		}
		return y.failed("unit model", y.pose())
	}
	if b, ok := m.(*entityBinding); ok && b.isPlotEntity() {
		if _, err := c.host.sourcePlotEntity(c.provider, b); err != nil {
			return err
		}
		if b.Kind != PlotParentEntity {
			return &nap.UnsupportedCurrent{Operation: "Plot Ground reached its separate ordinary POSE receiver"}
		}
		return c.host.posePlotParentWithRenderer(c.provider, b)
	}
	if f, ok := m.(*worldFlagRecord); ok {
		if err := c.flag(f); err != nil {
			return err
		}
		return c.host.poseWorldFlag(c.provider, f)
	}
	if model, ok := m.(*ordinaryEffectModel); ok {
		if err := c.ordinary(model); err != nil {
			return err
		}
		return c.host.poseOrdinaryEffect(c.provider, model)
	}
	_, runtime, sub, call, err := c.physical(m)
	if err != nil {
		return err
	}
	if sub != nil {
		return sub.updateModel(call)
	}
	return runtime.poseParent(call)
}
func (c unitSpatialPoseCalls) refused(m presentation.EntitySpatialModel, operation string, cause error) error {
	return c.host.isolateEntityRefusal(m, operation, cause)
}
func (c unitSpatialPoseCalls) finishPose(m presentation.EntitySpatialModel) {
	switch value := m.(type) {
	case *mapSignRecord:
		value.physical.fields.FinishUpdate()
	case *yieldSymbolOwner:
		value.fields.FinishUpdate()
	case *worldFlagRecord:
		value.current.Fields().FinishUpdate()
	case *entityBinding:
		value.unitFields.FinishUpdate()
	case *unitSubRuntime:
		value.fields.FinishUpdate()
	case *ordinaryEffectModel:
		value.fields.FinishUpdate()
	}
}
func (c unitSpatialPoseCalls) priority(m presentation.EntitySpatialModel) (int32, error) {
	value, ok := m.(interface {
		SpatialRenderPriority(gamecore.Provider) (int32, error)
	})
	if !ok {
		return 0, &nap.UnsupportedCurrent{Operation: "model cannot supply its first render key"}
	}
	return value.SpatialRenderPriority(c.provider)
}
func (c unitSpatialPoseCalls) class(m presentation.EntitySpatialModel) (int32, error) {
	value, ok := m.(interface{ SpatialRenderClass() int32 })
	if !ok {
		return 0, &nap.UnsupportedCurrent{Operation: "model cannot supply its second render key"}
	}
	return value.SpatialRenderClass(), nil
}
func (c unitSpatialPoseCalls) rootWorld(m presentation.EntitySpatialModel) ([3]float32, error) {
	if sign, ok := m.(*mapSignRecord); ok {
		if err := c.sign(sign); err != nil {
			return [3]float32{}, err
		}
		return sign.physical.rootWorld()
	}
	if y, ok := m.(*yieldSymbolOwner); ok {
		if err := c.yield(y); err != nil {
			return [3]float32{}, err
		}
		return y.rootWorld()
	}
	if b, ok := m.(*entityBinding); ok && b.isPlotEntity() {
		return c.host.plotRootWorld(c.provider, b)
	}
	if f, ok := m.(*worldFlagRecord); ok {
		if err := c.flag(f); err != nil {
			return [3]float32{}, err
		}
		root, err := f.current.Root()
		if err != nil {
			return [3]float32{}, err
		}
		world, err := f.current.Tree().World(root)
		return world.Translation, err
	}
	if model, ok := m.(*ordinaryEffectModel); ok {
		if err := c.ordinary(model); err != nil {
			return [3]float32{}, err
		}
		return model.rootWorld()
	}
	_, runtime, sub, _, err := c.physical(m)
	if err != nil {
		return [3]float32{}, err
	}
	root := runtime.parentRoot
	if sub != nil {
		root = sub.root
	}
	if runtime.tree == nil || root < 0 {
		return [3]float32{}, &nap.UnsupportedCurrent{Operation: "model root is null after render key lookup"}
	}
	world, err := runtime.tree.World(root)
	return world.Translation, err
}

func (c unitSpatialPoseCalls) flag(f *worldFlagRecord) error {
	if err := f.check(); err != nil {
		return err
	}
	owner, err := c.host.currentEntitySpatial()
	if err != nil {
		return err
	}
	if f.host != c.host || f.spatialOwner != owner || f.spatial == nil || f.spatial.Descriptor() != f.current.Fields().Descriptor {
		return errors.New("spatial WorldFlag callback reached a foreign or replaced WORLD entry")
	}
	return nil
}

func (c unitSpatialPoseCalls) yield(m *yieldSymbolOwner) error {
	if err := m.check(); err != nil {
		return err
	}
	owner, err := c.host.currentEntitySpatial()
	if err != nil {
		return err
	}
	if m.host != c.host || m.spatialOwner != owner || m.spatial == nil || m.spatial.Descriptor() != m.fields.Descriptor {
		return errors.New("spatial yield callback reached a foreign or replaced WORLD entry")
	}
	return nil
}

func (c unitSpatialPoseCalls) sign(record *mapSignRecord) error {
	if err := Check(c.provider); err != nil {
		return err
	}
	if err := record.checkPhysical(); err != nil {
		return err
	}
	if record.query.host != c.host {
		return errors.New("Sign spatial callback reached a foreign application")
	}
	owner, err := c.host.currentEntitySpatial()
	if err != nil {
		return err
	}
	if record.physical.spatialOwner != owner {
		return errors.New("Sign spatial callback reached a foreign WORLD")
	}
	entry := record.physical.spatial
	if entry == nil || entry.Descriptor() != record.physical.fields.Descriptor || entry.Model() != record {
		return errors.New("Sign spatial callback lost its actual descriptor/record entry")
	}
	return nil
}
