//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
)

func (p *GeometryResidency) CheckShaderTextureAccess(t *nap.CurrentShaderTechnique) error {
	if err := p.CheckShaderTextureRetirement(t); err != nil {
		return err
	}
	return p.checkShaderTechniqueOwner(t)
}

func (p *GeometryResidency) CheckShaderTextureRetirement(t *nap.CurrentShaderTechnique) error {
	if err := p.checkSourceTextureReleaseOwner(); err != nil {
		return err
	}
	if t == nil {
		return errors.New("effect texture access requires its actual technique")
	}
	program := p.findUnitFactoryProgram(t)
	if program == nil {
		return errors.New("effect texture access requires its retained factory program")
	}
	return program.check()
}

func (p *GeometryResidency) CheckShaderTextureChange(old, next nap.CurrentShaderTextureObject) error {
	if err := p.checkSourceTextureReleaseOwner(); err != nil {
		return err
	}
	check := func(value nap.CurrentShaderTextureObject) (*residentSourceTexture, error) {
		if value == nil {
			return nil, nil
		}
		r, ok := value.(*residentSourceTexture)
		if !ok || r == nil || r.pool != p || r.native == nil || r.gpuReferences == 0 {
			return nil, errors.New("effect texture has no retained GPU object in this renderer")
		}
		if len(r.extra) != 0 && uint32(len(r.extra)+1) != r.levels {
			return nil, errors.New("effect texture lost part of its authored mip batch")
		}
		for _, level := range r.extra {
			if level == nil {
				return nil, errors.New("effect texture lost an authored level")
			}
		}
		return r, nil
	}
	before, err := check(old)
	if err != nil {
		return err
	}
	after, err := check(next)
	if err != nil {
		return err
	}
	if after != nil {
		if !after.gpuReady.Load() {
			return errors.New("effect texture requires a complete valid GPU upload")
		}
		if after != before && after.gpuReferences == math.MaxUint32 {
			return errors.New("effect texture GPU reference count would overflow")
		}
	}
	return nil
}

func (p *GeometryResidency) RetainShaderTexture(value nap.CurrentShaderTextureObject) {
	value.(*residentSourceTexture).gpuReferences++
}
func (p *GeometryResidency) ReleaseShaderTexture(value nap.CurrentShaderTextureObject) {
	value.(*residentSourceTexture).releaseGPUTextureOnOwner()
}
