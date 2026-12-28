//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
	"errors"
	"fmt"
)

func (h *services) sourcePlotEntity(p gamecore.Provider, b *entityBinding) (*entityBinding, error) {
	if b != nil && b.plotFailure != nil {
		return nil, b.plotFailure
	}
	if err := Check(p); err != nil {
		return nil, err
	}
	client := activeClient.Load()
	if h == nil || client == nil || client.host != h || !h.render.live ||
		h.render.plotPoseDomain != terrain.PlotPoseSource || b == nil ||
		!b.isPlotEntity() || b.Removed || b.plotCurrent == nil ||
		b.unitSpatialHost != h || b.unitSpatial == nil ||
		b.unitSpatial.Descriptor() != b.unitFields.Descriptor {
		return nil, errors.New("Plot callback lost its physical SOURCE entity")
	}
	owner, err := h.currentEntitySpatial()
	if err != nil {
		return nil, err
	}
	if b.unitSpatialOwner != owner {
		return nil, errors.New("Plot callback belongs to another WORLD")
	}
	parent := b
	if b.Kind == PlotGroundEntity {
		parent = h.entities.byHolder[b.parent]
		if parent == nil || h.entities.byHolder[parent.ground] != b || parent.plotCurrent != b.plotCurrent {
			return nil, errors.New("Plot Ground lost its actual Parent")
		}
	}
	if parent.plotFailure != nil {
		return nil, parent.plotFailure
	}
	holder := h.entities.plotHolders[parent.Serial]
	if parent.Kind != PlotParentEntity || parent.Removed || parent.PlotBody == nil ||
		parent.PlotBody.Serial != parent.Serial || parent.sdk == 0 || holder == nil ||
		h.entities.byHolder[holder] != parent || h.entities.bySDK[parent.sdk] != holder {
		return nil, errors.New("Plot callback lost its exact SDK Parent association")
	}
	return parent, nil
}

func (h *services) advanceSourcePlotTime(p gamecore.Provider, b *entityBinding, delta float32) (err error) {
	defer func() {
		if b != nil {
			if b.plotFailure != nil {
				err = b.plotFailure
			} else if err != nil {
				b.plotFailure = err
			}
		}
	}()
	if _, err = h.sourcePlotEntity(p, b); err != nil {
		return err
	}
	if err = b.requirePlotContinuation(); err != nil {
		return err
	}
	if err = h.requirePlotConstructionComplete(); err != nil {
		return err
	}
	if h.unitFrame.activeFrame == nil {
		return errors.New("Plot TIME has no active Engine frame")
	}
	if b.Kind == PlotGroundEntity {
		return b.advancePlotTime(delta, plotEntityTimeCalls{})
	}
	return b.advancePlotTime(delta, h.plotTimeOperations(p, b,
		func() error { return h.rebuildPlotCurrent(p, b) },
		func() error { return h.freezePlotCurrent(p, b) }))
}

func (h *services) capturePlotTextureQueue(p gamecore.Provider, b *entityBinding) (func(int, int) error, error) {
	if _, err := h.sourcePlotEntity(p, b); err != nil {
		return nil, err
	}
	globe, err := h.currentGlobeRenderer()
	if err != nil {
		return nil, err
	}
	return func(x, y int) error {
		if _, err := h.sourcePlotEntity(p, b); err != nil {
			return err
		}
		if int(int32(x)) != x || int(int32(y)) != y {
			return errors.New("Plot texture coordinate exceeds the actual SDK int32 ABI")
		}
		if err := globe.QueuePlotTextureUpdate(int32(x), int32(y)); err != nil {
			return err
		}
		if _, err := h.sourcePlotEntity(p, b); err != nil {
			return err
		}
		return nil
	}, nil
}

func plotEntityTimeError(b *entityBinding, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("Entity serial%d Plot TIME: %w", b.Serial, err)
}

func (h *services) requirePhysicalPlotLayout(p gamecore.Provider, b *entityBinding, current *terrain.PlotCurrentBuilder, v *terrain.PlotLayout) error {
	parent, err := h.sourcePlotEntity(p, b)
	if err != nil {
		return err
	}
	if parent != b || current == nil || b.plotCurrent != current || b.plotRebuild != plotPlacementCompleting ||
		v == nil || v.Current == nil || v.Current.Parent == nil || v.Current.Ground == nil {
		return errors.New("Plot SOURCE layout lost its entered physical builder")
	}
	for _, part := range [...]terrain.PlotEntityPart{terrain.PlotParentEntityBody, terrain.PlotGroundEntityBody} {
		ref, err := current.EntityRoot(part)
		if err != nil {
			return err
		}
		tree, _, err := ref.Resolve()
		if err != nil {
			return err
		}
		expected := v.Current.Parent.CurrentTree
		if part == terrain.PlotGroundEntityBody {
			expected = v.Current.Ground.CurrentTree
		}
		if tree != expected {
			return errors.New("Plot SOURCE layout substituted its physical BODY")
		}
	}
	return nil
}

func (h *services) sourcePlotBodies(p gamecore.Provider, live []*entityBinding) ([]terrain.PlotBody, error) {
	sun, err := h.currentSunCapture(p)
	if err != nil {
		return nil, err
	}
	unitLight, mechLight, err := h.currentNamedLightCaptures(p)
	if err != nil {
		return nil, err
	}
	host := h.plotHostState(sun, unitLight, mechLight)
	out := make([]terrain.PlotBody, 0, len(live))
	for _, b := range live {
		if _, err := h.sourcePlotEntity(p, b); err != nil {
			return nil, err
		}
		ground := h.entities.byHolder[b.ground]
		if ground == nil || ground.Kind != PlotGroundEntity {
			return nil, errors.New("SOURCE Plot census lost its actual Ground")
		}
		if parent, err := h.sourcePlotEntity(p, ground); err != nil {
			return nil, err
		} else if parent != b {
			return nil, errors.New("SOURCE Plot census crossed a Parent association")
		}
		v := b.PlotBody.Clone()
		v.Host = host
		v.ParentFlags, v.GroundFlags = b.unitFields.Flags, ground.unitFields.Flags

		out = append(out, v)
	}
	return out, nil
}

func (h *services) plotUnitLightPath() string {
	if h.graphicsLights != nil && h.graphicsLights.units.asset != nil {
		return h.graphicsLights.units.asset.Path
	}
	return ""
}
