//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"errors"
)

func newMapSignRecord(ref MapSignRef, value MapSignValue) *mapSignRecord {
	return &mapSignRecord{ref: ref, value: value, physical: newSignEntity()}
}
func (r *mapSignRecord) checkPhysical() error {
	if r == nil || r.physical.retired || r.physical.retiring {
		return errors.New("Sign callback lost its physical allocation")
	}
	if r.physical.failure != nil {
		return r.physical.failure
	}
	if r.query.world != r.ref || r.query.owner != r.value.Owner {
		return errors.New("Sign callback lost its actual record identity")
	}
	return r.query.check()
}
func (r *mapSignRecord) SpatialVisible() (bool, error) {
	if err := r.checkPhysical(); err != nil {
		return false, err
	}
	return signVisible(r.value.Owner, r.query.visibilityCalls())
}
func (r *mapSignRecord) SpatialFlags() uint32     { return r.physical.fields.Flags }
func (r *mapSignRecord) SpatialRootPresent() bool { return !r.physical.model.owner.Borrow().IsNull() }
func (r *mapSignRecord) SpatialReady() (bool, error) {
	if err := r.checkPhysical(); err != nil {
		return false, err
	}
	return unitSpatialReady(&r.physical.fields, r.query.host.readSpatialVisibilityDD)
}
func (r *mapSignRecord) SpatialRenderPriority(gamecore.Provider) (int32, error) { return 0, nil }
func (r *mapSignRecord) SpatialRenderClass() int32                              { return signRenderClass }

func (r *mapSignRecord) registerPhysical() error {
	if err := r.checkPhysical(); err != nil {
		return err
	}
	s := &r.physical
	if !s.model.assembled || s.model.owner.Borrow().IsNull() {
		return s.failed(errors.New("Sign registration lacks its completed graph/model setter"))
	}
	s.fields.Flags |= 0x20
	entry, err := newEntitySpatialDescriptor(r, &s.fields)
	if err != nil {
		return s.failed(err)
	}
	s.spatial = entry
	root, err := s.model.borrowRoot()
	if err != nil {
		return s.failed(err)
	}
	if err := initializeEntitySpatialDescriptor(s.model.tree, root, s.fallback, &s.fields, func() (float32, error) {
		return detailFloat(r.query.provider, "EFFECT_DEFAULT_SIZE")
	}); err != nil {
		return s.failed(err)
	}
	s.spatialOwner, err = r.query.host.registerEntitySpatial(s.spatial)
	if err != nil {
		return s.failed(err)
	}
	return s.failed(s.model.releaseConstructorLocals())
}
func (r *mapSignRecord) posePhysical() error {
	if err := r.checkPhysical(); err != nil {
		return err
	}
	h, p := r.query.host, r.query.provider
	return r.physical.pose(func() (bool, error) { return h.plotAnimationDisabled, nil }, func(point [3]float32, normal, water bool) (float32, [3]float32, error) {
		land, ok := h.landscape.(*terrain.Relief)
		if !ok || land == nil {
			return 0, [3]float32{}, errors.New("Sign contour node lacks its actual terrain owner")
		}
		return land.SampleCurrentTerrainWithQueries(point, normal, water, func(axis int) (bool, error) { return h.currentMapWrap(p, axis) })
	})
}
func (r *mapSignRecord) unregisterPhysical() error {
	h := r.query.host
	if h == nil {
		return errors.New("Sign unregister lost its retained application owner")
	}
	s := &r.physical
	err := unitRetireSelection(&s.fields, h.enginePresent, h.done, func() error {
		h.entities.time.removeFirst(r)
		return h.removeUnitSpatial(s.spatialOwner, s.spatial, &s.fields)
	}, func() error {
		return h.withdrawSelectedEntity(r)
	}, func() error {
		root, err := s.model.borrowRoot()
		if err != nil {
			return err
		}
		return detachUnitSpatialRoot(s.model.tree, root)
	})
	if err == nil && s.fields.Descriptor == nil {
		s.spatial, s.spatialOwner = nil, nil
	}
	return err
}
func (r *mapSignRecord) retirePhysicalBase() error {
	h := r.query.host
	if h == nil {
		return errors.New("Sign base terminal lost its retained application owner")
	}
	return r.physical.retireBase(signCommonRetirement{
		unregister: r.unregisterPhysical,
		afterRoot: func() error {
			if h.done {
				return nil
			}
			return h.clearHoveredEntityIf(interfaceEntityIdentity{sign: r})
		},
	})
}

func (r *mapSignRecord) entityModelCutRecords() *nap.PlotCutRegistration {
	return r.physical.entityModelCutRecords()
}

var _ presentation.EntitySpatialModel = (*mapSignRecord)(nil)
var _ entityAuxModel = (*mapSignRecord)(nil)

func (r *mapSignRecord) retirePhysical() error {
	if r == nil || r.physical.retired {
		return errors.New("Sign terminal lost its live physical allocation")
	}
	s := &r.physical
	s.retiring = true
	if s.retireStep == 0 {
		if s.text != nil {
			if err := s.text.Destroy(); err != nil {
				return s.failed(err)
			}
			s.text = nil
		}
		s.retireStep = 1
	}
	if s.retireStep == 1 {
		if err := s.model.releaseBillboard(); err != nil {
			return s.failed(err)
		}
		s.retireStep = 2
	}
	if s.retireStep == 2 {
		r.value.Caption = nil
		s.retireStep = 3
	}
	if s.retireStep == 3 {
		if err := r.retirePhysicalBase(); err != nil {
			return s.failed(err)
		}
		s.retireStep = 4
	}
	s.retired = true
	return nil
}

func (r *mapSignRecord) retireWithCallerLocals() error {
	if r == nil || r.physical.retired {
		return errors.New("Sign terminal lost its live physical allocation")
	}
	r.physical.retiring = true
	if err := r.physical.model.finishCallerLocals(); err != nil {
		return r.physical.failed(err)
	}
	return r.retirePhysical()
}
