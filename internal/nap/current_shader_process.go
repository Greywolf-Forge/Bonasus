// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/assets"
)

func (a *CurrentAssets) InitializeShaderFactory() error {
	if a == nil || a.catalog == nil || a.issuer == nil {
		return errors.New("shader factory initialization requires its process asset owner")
	}
	if _, ok := a.geometry.(CurrentShaderFactoryBackend); !ok {
		return unsupportedCurrent("shader factory initialization requires the actual renderer factory receiver")
	}
	if a.shaderFactory == nil {
		factory, err := newEmptyCurrentShaderFactory(currentAssetShaderBackend{assets: a})
		if err != nil {
			return err
		}
		a.shaderFactory = factory
	}
	if a.shaderFactory.library == nil {
		mounted, err := a.catalog.EffectLibrary()
		if err != nil {
			return err
		}
		library, err := newCurrentEffectLibrary(mounted)
		if err != nil {
			return err
		}
		a.shaderFactory.library = library
	}
	if err := a.shaderFactory.initializeGlobalLibrary(); err != nil {
		return err
	}

	if library := a.shaderFactory.library; a.issuer.registeredShaders.Load() != library {
		a.issuer.registeredShaders.Store(library)
	}
	return nil
}

func (p *EffectIssuer) HasShaderGroup(mounted *assets.EffectLibrary, name string) (bool, error) {
	group, err := p.mountedShaderGroup(mounted, name)
	return group != nil, err
}

func (p *EffectIssuer) mountedShaderGroup(mounted *assets.EffectLibrary, name string) (*currentShaderGroup, error) {
	if p == nil || mounted == nil {
		return nil, errors.New("shader lookup lacks its mounted renderer process")
	}
	library := p.registeredShaders.Load()
	if library == nil || library.source != mounted {
		return nil, errors.New("shader lookup lacks the registered effect library for this mount")
	}
	return library.group(shaderCString(name))
}

func (a *CurrentAssets) RetireGeometryShader(ref CurrentAVReference) error {
	if a == nil || a.shaderFactory == nil {
		return unsupportedCurrent("Geometry terminal lacks the initialized process shader factory")
	}
	node := ref.node
	if node == nil || node.effectSnapshot || node.geometry == nil ||
		node.geometry.issuer != a.issuer ||
		(node.geometry.assets != nil && node.geometry.assets != a) {
		return unsupportedCurrent("Geometry factory retirement requires this process physical receiver")
	}

	if err := a.shaderFactory.abandonGeometryAssignment(node); err != nil {
		return err
	}
	return setCurrentGeometryShader(node, nil)
}
