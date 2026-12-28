//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type graphicsResidencyBinding struct {
	bound bool
	state geometryRendererStateReceiver
}

func RefreshApplicationGeometryResidency(p gamecore.Provider, observed presentation.SourceDeviceCapabilities) error {
	h, err := preMenuOwner(p)
	if err != nil {
		return err
	}
	binding := h.graphicsBinding
	if binding == nil || !binding.bound || binding.state == nil || h.graphicsAssets == nil {
		return errors.New("application graphics refresh requires its live renderer binding")
	}
	return initializeGeometryRendererState(binding.state, observed, h.graphicsAssets.InitializeShaderFactory)
}

func BindApplicationGeometryResidency(p gamecore.Provider, backend nap.GeometryResidencyBackend, observed presentation.SourceDeviceCapabilities) (func() error, error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return nil, err
	}
	return h.bindGeometryResidency(backend, observed)
}

func BindGeometryResidency(p gamecore.Provider, backend nap.GeometryResidencyBackend) (func() error, error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if !h.render.live || h.render.geometryBound {
		return nil, errors.New("geometry residency requires one live graphics renderer and asset owner")
	}
	detach, err := h.bindGeometryResidency(backend, h.render.sourceCapabilities)
	if err != nil {
		return nil, err
	}
	epoch, bound := h.render.epoch, true
	h.render.geometryBound = true
	return func() error {
		if !bound {
			return nil
		}
		if err := detach(); err != nil {
			return err
		}
		if h.render.epoch == epoch {
			h.render.geometryBound = false
		}
		bound = false
		return nil
	}, nil
}

func (h *services) bindGeometryResidency(backend nap.GeometryResidencyBackend, observed presentation.SourceDeviceCapabilities) (func() error, error) {
	if backend == nil || h.graphicsAssets == nil || h.graphicsBinding != nil {
		return nil, errors.New("geometry residency requires one application renderer and asset owner")
	}
	lighting, ok := backend.(geometryRendererStateReceiver)
	if !ok {
		return nil, &nap.UnsupportedCurrent{Operation: "geometry binding lacks its actual render-state/sampler reset receiver"}
	}
	process, err := h.graphicsAssets.SourceTexturePolicyOwner()
	if err != nil {
		return nil, err
	}
	var detachPolicy func()
	if binder, ok := backend.(interface {
		BindSourceTexturePolicy(*nap.EffectIssuer) (func(), error)
	}); ok {
		detachPolicy, err = binder.BindSourceTexturePolicy(process)
		if err != nil {
			return nil, err
		}
	}

	var retire func(nap.CurrentEffectReference) error
	if receiver, ok := backend.(interface {
		RetireCurrentEffect(nap.CurrentEffectReference) error
	}); ok {
		retire = receiver.RetireCurrentEffect
	}
	var retireMaterial func(*nap.NIFMaterialPropertyRaw) error
	if receiver, ok := backend.(interface {
		RetireCurrentMaterial(*nap.NIFMaterialPropertyRaw) error
	}); ok {
		retireMaterial = receiver.RetireCurrentMaterial
	}
	var retireDraw func(nap.CurrentGeometryDrawBorrow) error
	if receiver, ok := backend.(nap.GeometryDrawRetirementBackend); ok {
		retireDraw = receiver.RetireCurrentGeometryDraw
	}
	var retireData func(*nap.CurrentGeometryData) error
	if receiver, ok := backend.(nap.GeometryDataRetirementBackend); ok {
		retireData = receiver.RetireGeometryData
	}
	var retireSkin func(nap.CurrentSkinReference) error
	if receiver, ok := backend.(interface {
		RetireCurrentSkin(nap.CurrentSkinReference) error
	}); ok {
		retireSkin = receiver.RetireCurrentSkin
	}
	var retireSkinPartition func(nap.CurrentSkinPartitionReference) error
	if receiver, ok := backend.(interface {
		RetireCurrentSkinPartition(nap.CurrentSkinPartitionReference) error
	}); ok {
		retireSkinPartition = receiver.RetireCurrentSkinPartition
	}

	h.graphicsAssets.SetGeometryBackend(backend)

	if err = initializeGeometryRendererState(lighting, observed, h.graphicsAssets.InitializeShaderFactory); err != nil {
		cleanup := lighting.InvalidateOrdinaryLighting()
		h.graphicsAssets.SetGeometryBackend(nil)
		if detachPolicy != nil {
			detachPolicy()
		}
		return nil, errors.Join(err, cleanup)
	}
	process.SetGeometryRetirement(h.graphicsAssets.RetireGeometryShader)
	process.SetEffectRetirement(retire)
	process.SetMaterialRetirement(retireMaterial)
	process.SetGeometryDrawRetirement(retireDraw)
	process.SetGeometryDataRetirement(retireData)
	process.SetSkinRetirement(retireSkin)
	process.SetSkinPartitionRetirement(retireSkinPartition)
	binding := &graphicsResidencyBinding{bound: true, state: lighting}
	h.graphicsBinding = binding
	return func() error {
		if !binding.bound {
			return nil
		}
		if h.graphicsBinding != binding {
			return errors.New("geometry residency lost its application binding")
		}

		if err := lighting.InvalidateOrdinaryLighting(); err != nil {
			return err
		}
		process.SetGeometryRetirement(nil)
		process.SetEffectRetirement(nil)
		process.SetMaterialRetirement(nil)
		process.SetGeometryDrawRetirement(nil)
		process.SetGeometryDataRetirement(nil)
		process.SetSkinRetirement(nil)
		process.SetSkinPartitionRetirement(nil)
		h.graphicsAssets.SetGeometryBackend(nil)
		if detachPolicy != nil {
			detachPolicy()
		}
		binding.bound = false
		h.graphicsBinding = nil
		return nil
	}, nil
}

type geometryRendererStateReceiver interface {
	ResetOrdinaryLighting() error
	ResetCurrentSamplerSRGBFromCapabilities(presentation.SourceDeviceCapabilities) error
	InvalidateOrdinaryLighting() error
}

func initializeGeometryRendererState(receiver geometryRendererStateReceiver, observed presentation.SourceDeviceCapabilities, initializeFactory func() error) error {
	if err := receiver.ResetOrdinaryLighting(); err != nil {
		return err
	}
	if err := observed.Validate(); err != nil {
		return err
	}
	if err := receiver.ResetCurrentSamplerSRGBFromCapabilities(observed); err != nil {
		return err
	}
	return initializeFactory()
}
