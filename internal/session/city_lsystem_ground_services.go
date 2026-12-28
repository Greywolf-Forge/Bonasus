//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

func (h *services) generateCityLSystemLayout(p gamecore.Provider, b *entityBinding, c *cityLSystemRuntime, layout lsystem.CityLayout) (bool, error) {
	if c == nil || b == nil || b.Kind != CityEntity || b.sdk == 0 ||
		c.sdkCity != b.sdk || h.entities.byHolder[h.entities.bySDK[b.sdk]] != b {
		return false, errors.New("City layout outside its actual SDK binding")
	}
	if err := c.generateRetainedLayout(layout); err != nil {
		return false, err
	}
	source := h.cityAttributeSource(p, c.sdkCity)
	err := c.materializeGround(cityGroundInputs{
		world: layout.Pose.World,
		allow: func(attributes []lsystem.AttributePayload) (bool, error) {
			return lsystem.CityDecorationAllowedFrom(attributes, source)
		},
		lookupBuildingScale: func() error {
			_, err := h.detailFader(p, "CITY_BUILDING_SCALE")
			return err
		},
		directory: func() (string, error) { return MiscPath(p, "GENERIC_BUILDING_DIR") },
		groundScale: func() (float32, error) {
			fader, err := h.detailFader(p, "CITY_GROUND_SCALE")
			if err != nil {
				return 0, err
			}
			keys, err := fader.keysNow()
			if err != nil {
				return 0, err
			}
			return keys[0].Value, nil
		},
		plotPoint: func() ([2]float32, error) { return h.cityPlotPoint(p, c.sdkCity) },
		assets:    h.graphicsAssets, effects: nap.ProcessEffects(),
		clock: &h.inlineTime, particles: h.particleProcess,
	})
	if err != nil {
		return false, err
	}
	return c.genericRemaining <= 0, nil
}
