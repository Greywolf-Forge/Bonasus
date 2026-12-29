//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"
	"math"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

type worldRenderState struct {
	namedInputs      *currentNamedShaderInputs
	spatialFrame     entitySpatialFrameState
	entityRefusals   map[entityRefusal]struct{}
	modelAux         *entityModelAux
	spatial          *presentation.EntitySpatialOwner
	spatialEpoch     uint32
	epoch            uint32
	mask             presentation.RenderMask
	live             bool
	plotShaders      bool
	geometryBound    bool
	cameraBootstrap  WorldCameraBootstrap
	plotRetirement   PlotRetirementReceiver
	plotActorChanges PlotActorChangesReceiver
	plotRegion       PlotRegionReceiver
	plotPose         PlotPoseReceiver
	plotMaterialize  PlotMaterializationReceiver
	plotBinding      *plotPublicationBinding
	plotConstruction *plotConstructionScope
	plotPoseDomain   terrain.PlotPoseDomain

	sourceCapabilities presentation.SourceDeviceCapabilities
}

func OpenWorldRenderer(p gamecore.Provider, plotShaders bool, observed presentation.SourceDeviceCapabilities) (func(), error) {
	if err := Check(p); err != nil {
		return nil, err
	}
	h := activeClient.Load().host
	closeRenderer, err := h.render.openWorldRenderer(plotShaders, observed)
	if err != nil {
		return nil, err
	}
	if err := h.bindCurrentNamedLightInputs(); err != nil {
		closeRenderer()
		return nil, err
	}

	if binding := h.graphicsBinding; h.privateScenes == nil && binding != nil && binding.bound {
		if renderer, ok := binding.state.(presentation.PrivateSceneRenderer); ok {
			h.privateScenes = &privateSceneRegistry{renderer: renderer, applicationWorld: true}
		}
	}
	epoch := h.render.epoch
	h.installPlotRetirementBoundary(epoch)
	return func() {
		closeRenderer()
		if h.render.epoch == epoch {
			h.entities.beforePlotRetire = nil
			h.render.plotRetirement, h.render.plotActorChanges, h.render.plotRegion, h.render.plotPose, h.render.plotMaterialize = nil, nil, nil, nil, nil
			h.render.plotBinding = nil
		}
	}, nil
}

func (r *worldRenderState) openWorldRenderer(plotShaders bool, observed presentation.SourceDeviceCapabilities) (func(), error) {
	if r.live {
		return nil, errors.New("world renderer is already bound")
	}
	r.sourceCapabilities = presentation.SourceDeviceCapabilities{}
	r.plotShaders = false
	if r.epoch == math.MaxUint32 {
		return nil, errors.New("world renderer identity is exhausted")
	}
	if err := observed.Validate(); err != nil {
		return nil, err
	}
	if r.plotConstruction != nil && r.plotConstruction.active {
		return nil, r.plotConstruction.fail(errors.New("cannot replace an active Plot construction WORLD"))
	}
	r.epoch++
	r.plotConstruction = nil
	r.plotPoseDomain = terrain.PlotPoseUnbound
	epoch := r.epoch
	r.mask, r.live = presentation.InitialRenderMask, true
	r.plotShaders = plotShaders
	r.sourceCapabilities = observed

	if r.namedInputs == nil {
		r.namedInputs = newCurrentNamedShaderInputs()
	}
	return func() {
		if r.epoch == epoch {
			if s := r.plotConstruction; s != nil {
				if s.active {
					s.fail(errors.New("WORLD closed during Plot construction"))
				}
				s.closed = true
			}
			r.live = false
			r.plotShaders = false
			r.sourceCapabilities = presentation.SourceDeviceCapabilities{}
		}
	}, nil
}

func WorldRenderMask(p gamecore.Provider) (presentation.RenderMask, error) {
	if err := Check(p); err != nil {
		return 0, err
	}
	r := &activeClient.Load().host.render
	if !r.live {
		return 0, nil
	}
	return r.mask, nil
}

func (h *services) renderQuery(name string, receiver, rawBit int32) (int32, int32, error) {
	r := &h.render
	if name == "renderReceiver" {
		if r.live {
			return int32(r.epoch), 0, nil
		}
		return 0, 0, nil
	}
	if receiver == 0 {
		return 0, 0, nil
	}
	if !r.live || uint32(receiver) != r.epoch {
		return 0, 0, errors.New("retired CyEngine receiver")
	}
	bit := presentation.RenderMask(rawBit)
	switch bit {
	case presentation.RenderCityBillboard, presentation.RenderUnitFlag, presentation.RenderSelectionCursor, presentation.RenderCulture:
	default:
		return 0, 0, errors.New("unknown Python render visibility bit")
	}
	previous := r.mask
	switch name {
	case "setRenderBit":
		r.mask |= bit
	case "clearRenderBit":
		r.mask &^= bit
	}
	if previous != r.mask {
		h.entities.visualRevision++
	}
	return int32(truth(r.mask.Shows(bit))), 0, nil
}
