//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

func (e *entityRegistry) lsystemInstancePool() (*lsystem.InstancePool, error) {
	if e.plotPool == nil {
		pool, err := lsystem.NewInstancePool(32)
		if err != nil {
			return nil, err
		}
		e.plotPool = pool
	}
	return e.plotPool, nil
}

func (h *services) constructCityLSystem(p gamecore.Provider, b *entityBinding, tree *nap.CurrentTree, c *cityLSystemRuntime) error {
	if h == nil || c == nil || b == nil || b.Kind != CityEntity || b.sdk == 0 || h.entities.byHolder[h.entities.bySDK[b.sdk]] != b {
		return errors.New("City LSystem phase outside its actual SDK binding")
	}
	pool, err := h.entities.lsystemInstancePool()
	if err != nil {
		return c.fail(err)
	}
	return c.constructGraphLibrary(b.sdk, tree, &h.cityLibrary, pool, func() (*lsystem.Definition, error) {
		return h.cityDefinition(p)
	}, h.attachCityLSystemSun, func() (uint8, error) {
		if h.plotGraphicsProcess == nil {
			return 0, errors.New("City constructor reached unavailable process fields")
		}
		return h.plotGraphicsProcess.cityLayoutDebug, nil
	}, func() error {
		return h.prepareCityLSystemLayout(p, b, c)
	})
}

func (h *services) attachCityLSystemSun(tree *nap.CurrentTree, root int) error {
	manager := h.graphicsLights
	if manager == nil {
		return errors.New("City LSystem Sun attachment lacks its constructed light owner")
	}
	if manager.failure != nil {
		return manager.failure
	}
	light := manager.sun
	if light.asset == nil || light.asset.Origin == nil {
		return errors.New("City LSystem Sun attachment lost its actual selected light")
	}
	ref, err := light.asset.Origin.Tree().EffectReference(light.object)
	if err != nil {
		return err
	}
	return tree.AttachEffectReference(root, ref)
}
