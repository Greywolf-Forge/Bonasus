//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

func (b *entityBinding) isPlotEntity() bool {
	return b != nil && (b.Kind == PlotParentEntity || b.Kind == PlotGroundEntity)
}

func (b *entityBinding) plotEntityPart() (terrain.PlotEntityPart, error) {
	if b != nil {
		switch b.Kind {
		case PlotParentEntity:
			return terrain.PlotParentEntityBody, nil
		case PlotGroundEntity:
			return terrain.PlotGroundEntityBody, nil
		}
	}
	return 0, errors.New("Plot operation lacks its typed entity binding")
}

func (b *entityBinding) plotEntityRoot() (nap.CurrentAVReference, error) {
	part, err := b.plotEntityPart()
	if err != nil {
		return nap.CurrentAVReference{}, err
	}
	return b.plotCurrent.EntityRoot(part)
}

func (h *services) constructPlotCurrent(p gamecore.Provider, parent *entityBinding) error {
	if !h.render.live {
		return nil
	}
	if _, err := h.currentEntitySpatial(); err != nil {
		return err
	}
	if h.graphicsAssets == nil {
		return errors.New("Plot constructor has no graphical SOURCE owner")
	}
	if parent == nil || parent.Kind != PlotParentEntity || parent.PlotBody == nil || parent.plotCurrent != nil {
		return errors.New("Plot constructor lost its fresh Parent")
	}
	ground := h.entities.byHolder[parent.ground]
	if ground == nil || ground.Kind != PlotGroundEntity || h.entities.byHolder[ground.parent] != parent || ground.plotCurrent != nil {
		return errors.New("Plot constructor lost its fresh Ground")
	}
	sun, err := h.currentSunCapture(p)
	if err != nil {
		return err
	}
	if sun == nil {
		return errors.New("Plot constructor has no actual Sun capture")
	}
	unitLight, mechLight, err := h.currentNamedLightCaptures(p)
	if err != nil {
		return err
	}
	parent.PlotBody.Host = h.plotHostState(sun, unitLight, mechLight)
	parent.PlotBody.UnitLight = h.plotUnitLightPath()
	parent.plotRenderClass = int32(parent.PlotBody.ParentClass)
	ground.plotRenderClass = int32(parent.PlotBody.GroundClass)
	parent.unitFields.Rate, ground.unitFields.Rate = parent.rate, ground.rate
	parent.unitFields.Flags |= 0x21
	ground.unitFields.Flags |= 0x21
	binding := func(part terrain.PlotEntityPart) (*entityBinding, error) {
		switch part {
		case terrain.PlotParentEntityBody:
			return parent, nil
		case terrain.PlotGroundEntityBody:
			return ground, nil
		default:
			return nil, errors.New("Plot lifetime reached an unknown body")
		}
	}
	current, err := parent.PlotBody.BeginPlotCurrentWithEntities(
		&h.inlineTime, h.currentAttachServices(p), h.graphicsAssets,
		terrain.PlotEntityLifecycle{
			Register: func(current *terrain.PlotCurrentBuilder, part terrain.PlotEntityPart) error {

				parent.plotCurrent, ground.plotCurrent = current, current
				b, err := binding(part)
				if err != nil {
					return err
				}
				return h.registerPlotEntity(p, parent, b)
			},
			Unregister: func(current *terrain.PlotCurrentBuilder, part terrain.PlotEntityPart) error {
				b, err := binding(part)
				if err != nil {
					return err
				}
				if b.plotCurrent != current {
					return errors.New("Plot terminal changed its physical builder")
				}
				return h.retirePlotEntity(b)
			},
		})

	parent.plotCurrent, ground.plotCurrent = current, current
	return err
}

func (h *services) registerPlotEntity(p gamecore.Provider, parent, b *entityBinding) error {
	b.unitSpatialHost = h
	var err error
	b.unitSpatial, err = newEntitySpatialDescriptor(b, &b.unitFields)
	if err != nil {
		return err
	}
	ref, err := b.plotEntityRoot()
	if err != nil {
		return err
	}
	tree, root, err := ref.Resolve()
	if err != nil {
		return err
	}
	if err := initializeEntitySpatialDescriptorWith(tree, root, nil, &b.unitFields,
		func() (float32, error) { return detailFloat(p, "EFFECT_DEFAULT_SIZE") },
		func() (float32, error) { return parent.PlotBody.PlotSize * float32(.8), nil },
		func() ([3]float32, error) {

			local, err := tree.Local(root)
			return local.Translation, err
		}); err != nil {
		return err
	}
	descriptor := b.unitFields.Descriptor
	projection := lsystem.SceneBound{Center: descriptor.Center, Radius: descriptor.Radius}
	if b == parent {
		parent.PlotBody.ParentDescriptor = projection
		parent.PlotBody.ParentFlags = b.unitFields.Flags
	} else {
		parent.PlotBody.GroundDescriptor = projection
		parent.PlotBody.GroundFlags = b.unitFields.Flags
	}
	b.unitTimeOrdinal, b.unitSpatialOwner, err = h.registerEngineEntity(b.unitSpatial, 3)
	return err
}

func (h *services) retirePlotEntity(b *entityBinding) error {
	err := unitRetireSelection(&b.unitFields, h.enginePresent, h.done, func() error {
		h.entities.time.removeFirst(b)
		b.unitTimeOrdinal = 0
		return h.removeUnitSpatial(b.unitSpatialOwner, b.unitSpatial, &b.unitFields)
	}, func() error {
		return h.withdrawSelectedEntity(b)
	}, func() error {
		ref, err := b.plotEntityRoot()
		if err != nil || ref.IsNull() {
			return err
		}
		tree, root, err := ref.Resolve()
		if err != nil {
			return err
		}
		return detachUnitSpatialRoot(tree, root)
	})
	if err == nil && b.unitFields.Descriptor == nil {
		b.unitSpatial, b.unitSpatialOwner = nil, nil
	}
	return err
}
