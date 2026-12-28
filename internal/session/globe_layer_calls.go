//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
)

func (h *services) updateGlobeLayerMode(p gamecore.Provider, old, next uint32) error {

	if _, err := ReadGlobeLayers(p); err != nil {
		return err
	}
	m := h.globeLayers
	return m.changeMode(old, next, globeLayerModeCalls{
		required: func(ordinal int32) (bool, error) {
			row, err := m.row(ordinal)
			return row.GlobeRequired, err
		},
		enter:         func(ordinal int32) error { return h.enterGlobeLayer(p, ordinal) },
		leave:         func(ordinal int32) error { return h.leaveGlobeLayer(p, ordinal) },
		interfaceMode: func() int32 { return h.pointer.mode },
		setMode:       func(mode int32) error { return h.setMode(p, mode) },
		isDirty:       func(bit int32) bool { return h.interfaceBits[bit] },
		dirty: func(bit int32, value bool) error {
			h.setDirty(bit, value)
			return nil
		},
	})
}

func (h *services) globeStrategyCalls(p gamecore.Provider, ordinal int32) globeStrategyCalls {
	return globeStrategyCalls{
		detailMode:    h.currentDetailMode,
		option:        func() int { return h.globeLayers.options[ordinal] },
		interfaceMode: func() int32 { return h.pointer.mode },
		setMode:       func(mode int32) error { return h.setMode(p, mode) },
	}
}

func (h *services) enterGlobeLayer(p gamecore.Provider, ordinal int32) error {
	if err := h.globeLayers.textureBoundary("enterGlobeLayer"); err != nil {
		return err
	}
	row, err := h.globeLayers.row(ordinal)
	if err != nil {
		return err
	}
	if row.SDKType < 0 {
		return h.globeLayers.enterStrategy(h.globeStrategyCalls(p, ordinal))
	}

	sdkType, option := int32(row.SDKType), int32(h.globeLayers.options[ordinal])
	return h.globeLayers.enterSDKTexture(globeLayerTextureCalls{
		denseUpload: true,
		publish: func(data sdkGlobeLayerData) error {
			owner, ok := data.owner.(*nativeGlobeLayerResult)
			if !ok || owner == nil || owner.ptr == nil || owner.tid != h.tid {
				return &nap.UnsupportedCurrent{Operation: "Globe indicators lost SDK owner"}
			}
			next, e := h.copyPlotIndicators(p, row, int(option), owner.ptr)
			if e != nil {
				return e
			}
			h.globeLayers.indicators = next
			h.setDirty(3, true)
			return nil
		},
		data:      func() (sdkGlobeLayerData, error) { return h.currentGlobeLayerData(p, sdkType, option) },
		numPlots:  func() (int32, error) { return h.currentGlobeNumPlots(p) },
		dimension: func(axis int) (int32, error) { return h.currentGlobeMapDimension(p, axis) },
		plotXY:    func(index uint32) (int32, int32, error) { return h.currentGlobePlotXY(p, index) },
		assets:    func() *nap.CurrentAssets { return h.graphicsAssets },
		globe:     h.currentGlobeRenderer,
	})
}

func (h *services) leaveGlobeLayer(p gamecore.Provider, ordinal int32) error {
	if err := h.globeLayers.textureBoundary("leaveGlobeLayer"); err != nil {
		return err
	}
	row, err := h.globeLayers.row(ordinal)
	if err != nil {
		return err
	}
	if row.SDKType < 0 {
		h.lines.finish()
		return h.globeLayers.leaveStrategy(h.globeStrategyCalls(p, ordinal))
	}
	globe, err := h.currentGlobeRenderer()
	if err != nil {
		return err
	}
	if globe != nil {
		if err := globe.ApplyLayerMap(nil); err != nil {
			return err
		}
	}

	h.globeLayers.indicators = nil
	h.setDirty(3, true)
	return nil
}

func (h *services) finishGlobeLayer(p gamecore.Provider) error {
	if _, err := ReadGlobeLayers(p); err != nil {
		return err
	}
	m := h.globeLayers
	if m.current == -1 {
		return nil
	}
	row, err := m.row(m.current)
	if err != nil {
		return err
	}
	if row.SDKType >= 0 {
		return nil
	}
	return m.finishStrategyInput()
}
