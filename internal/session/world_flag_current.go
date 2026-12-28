//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

var worldFlagRenderClass int32 = 23

func (f *worldFlagRecord) failed(action string, err error) error {
	if err == nil {
		return nil
	}
	if f.failure == nil {
		f.failure = fmt.Errorf("WorldFlag serial%d %s Main=%q Coin=%q: %w", f.state.Serial, action, f.state.Appearance.KFM, f.state.CoinKFM, err)
	}
	return f.failure
}

func (f *worldFlagRecord) check() error {
	if f == nil || f.host == nil || f.current == nil {
		return errors.New("WorldFlag lacks its physical SDK/Actor owner")
	}
	if f.failure != nil {
		return f.failure
	}
	if f.retiring || f.current.Retired() {
		return errors.New("WorldFlag callback reached its terminal owner")
	}
	if f.incarnation == 0 || f.incarnation != f.host.render.epoch {
		return errors.New("WorldFlag callback reached a different WORLD incarnation")
	}
	if f.holder == nil {
		if !slices.Contains(f.host.plots.pendingFlags, f) {
			return errors.New("WorldFlag constructor lost its retained caller prefix")
		}
	} else {
		v := f.host.plots.handles[f.holder]
		if v == nil || v.flag != f || v.Serial == 0 || v.Serial != f.state.Serial {
			return errors.New("WorldFlag callback lost its actual native holder")
		}
	}
	return f.current.Error()
}

func (f *worldFlagRecord) initializeSpatial(p gamecore.Provider) error {
	root, err := f.current.Root()
	if err != nil {
		return err
	}
	f.spatial, err = newEntitySpatialDescriptor(f, f.current.Fields())
	if err != nil {
		return err
	}
	if err = initializeEntitySpatialDescriptor(f.current.Tree(), root, nil, f.current.Fields(), func() (float32, error) { return detailFloat(p, "EFFECT_DEFAULT_SIZE") }); err != nil {
		return err
	}
	f.spatialOwner, err = f.host.registerEntitySpatial(f.spatial)
	return err
}

func (*worldFlagRecord) entityModelCutRecords() *nap.PlotCutRegistration        { return nil }
func (*worldFlagRecord) SpatialRenderClass() int32                              { return worldFlagRenderClass }
func (*worldFlagRecord) SetSpatialRenderClass(value int32)                      { worldFlagRenderClass = value }
func (*worldFlagRecord) SpatialRenderPriority(gamecore.Provider) (int32, error) { return 0, nil }
func (f *worldFlagRecord) SpatialFlags() uint32                                 { return f.current.Fields().Flags }
func (f *worldFlagRecord) SpatialRootPresent() bool {
	return f.current != nil && f.current.RootPresent()
}
func (f *worldFlagRecord) SpatialVisible() (bool, error) {
	if err := f.check(); err != nil {
		return false, err
	}
	if _, err := currentUnitSpatialOwner(f.host, f.spatialOwner); err != nil {
		return false, err
	}
	return f.host.render.mask.Shows(presentation.RenderMask(0x2008)), nil
}
func (f *worldFlagRecord) SpatialReady() (bool, error) {
	if err := f.check(); err != nil {
		return false, err
	}
	client := activeClient.Load()
	if client == nil || client.host != f.host {
		return false, errors.New("WorldFlag v54 lost the live SDK caller")
	}
	return f.ready(client.provider)
}

type worldFlagHolder struct {
	ptr    unsafe.Pointer
	serial uint64
}

func (p *plotScene) orderedFlagHolders() []worldFlagHolder {
	if p.flagOrder == nil {
		order := make([]worldFlagHolder, 0, len(p.activeFlags)+len(p.flagPool))
		for holder, visual := range p.handles {
			if visual != nil && visual.flag != nil {
				order = append(order, worldFlagHolder{holder, visual.Serial})
			}
		}
		slices.SortFunc(order, func(a, b worldFlagHolder) int { return cmp.Compare(a.serial, b.serial) })
		p.flagOrder = order
	}
	return p.flagOrder
}

func (h *services) captureWorldFlagLifetimes(frame presentation.UnitFrame, out *presentation.UnitFramePublication) error {
	out.WorldFlags = presentation.WorldFlagLifetimes{}
	if len(h.plots.pendingFlags) != 0 {
		return errors.New("WorldFlag lifetime census reached an unpublished constructor prefix")
	}
	order := h.plots.orderedFlagHolders()
	out.WorldFlags.Serials = slices.Grow(out.WorldFlags.Serials, len(order))
	var last uint64
	for _, entry := range order {
		visual := h.plots.handles[entry.ptr]
		if visual == nil || visual.flag == nil {
			return errors.New("WorldFlag lifetime census lost a native holder")
		}
		f := visual.flag
		if f.current == nil || f.current.Retired() {
			return errors.New("WorldFlag native holder outlived its actual physical owner")
		}
		if f.host != h || f.holder != entry.ptr || visual.Serial != entry.serial || visual.Serial != f.state.Serial || visual.Serial <= last {
			return errors.New("WorldFlag lifetime census has a duplicate or replaced native identity")
		}
		if f.incarnation != frame.Incarnation {
			return errors.New("WorldFlag lifetime census reached a foreign WORLD incarnation")
		}
		last = visual.Serial
		out.WorldFlags.Serials = append(out.WorldFlags.Serials, visual.Serial)
	}
	out.WorldFlags.Complete = true
	return nil
}

func (h *services) unregisterWorldFlagSpatial(f *worldFlagRecord) error {
	fields := f.current.Fields()
	err := unitRetireSelection(fields, h.enginePresent, h.done, func() error {
		h.entities.time.removeFirst(f)
		return h.removeUnitSpatial(f.spatialOwner, f.spatial, fields)
	}, func() error {
		return h.withdrawSelectedEntity(f)
	}, func() error {
		root, err := f.current.Root()
		if err != nil {
			return err
		}
		return detachUnitSpatialRoot(f.current.Tree(), root)
	})
	if err == nil && fields.Descriptor == nil {
		f.spatial, f.spatialOwner = nil, nil
	}
	return err
}

func (h *services) retireWorldFlag(f *worldFlagRecord) error {
	if f == nil || f.current == nil {
		return errors.New("WorldFlag terminal lost its retained physical owner")
	}
	if f.current.Retired() {
		return nil
	}
	f.retiring = true
	f.traceSourceLifecycle("retire.begin", worldFlagTraceContext{}, nil)
	err := f.current.RetireWith(func() error {
		return h.unregisterWorldFlagSpatial(f)
	}, func() error {
		if h.done {
			return nil
		}
		return h.clearHoveredEntityIf(interfaceEntityIdentity{flag: f})
	})
	f.traceSourceLifecycle("retire.end", worldFlagTraceContext{}, err)
	return err
}

func (h *services) retireWorldFlags() error {
	for len(h.plots.pendingFlags) != 0 {
		f := h.plots.pendingFlags[0]
		if err := h.retireWorldFlag(f); err != nil {
			return err
		}
		h.plots.pendingFlags = h.plots.pendingFlags[1:]
	}

	for _, holder := range h.plots.flagPool {
		v := h.plots.handles[holder]
		if v == nil || v.flag == nil {
			return errors.New("WorldFlag pool lost its physical holder")
		}
		if err := h.retireWorldFlag(v.flag); err != nil {
			return err
		}
	}
	for _, v := range h.plots.handles {
		if v != nil && v.flag != nil {
			if err := h.retireWorldFlag(v.flag); err != nil {
				return err
			}
		}
	}
	return nil
}

var _ presentation.EntitySpatialModel = (*worldFlagRecord)(nil)
