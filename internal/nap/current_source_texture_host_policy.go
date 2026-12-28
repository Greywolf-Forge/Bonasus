// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"strings"
	"sync"
)

type CurrentSourceTexturePaletteResolver interface {
	ResolveSourceTexturePaletteKey(filename string, readPath func() (string, bool, error)) (string, error)
}

type sourceTextureProcessPolicy struct {
	mu          sync.RWMutex
	initialized bool
	preload     byte
	dropPixels  byte
	defaultMips byte
	searchPath  *string
	resolver    CurrentSourceTexturePaletteResolver
}

func (p *EffectIssuer) SourceTexturePreloadEnabled() (bool, error) {
	if p == nil {
		return false, errors.New("source texture policy has no process owner")
	}
	p.texturePolicy.mu.RLock()
	defer p.texturePolicy.mu.RUnlock()
	if !p.texturePolicy.initialized {
		return false, errors.New("source texture policy has no PE/loader initialization")
	}
	return p.texturePolicy.preload != 0, nil
}

func (p *EffectIssuer) SourceTextureDropPixelsEnabled() (bool, error) {
	if p == nil {
		return false, errors.New("source texture policy has no process owner")
	}
	p.texturePolicy.mu.RLock()
	defer p.texturePolicy.mu.RUnlock()
	if !p.texturePolicy.initialized {
		return false, errors.New("source texture policy has no PE/loader initialization")
	}
	return p.texturePolicy.dropPixels != 0, nil
}

func (p *EffectIssuer) SourceTextureDefaultMipsEnabled() (bool, error) {
	if p == nil {
		return false, errors.New("source texture default mips have no process owner")
	}
	p.texturePolicy.mu.RLock()
	defer p.texturePolicy.mu.RUnlock()
	if !p.texturePolicy.initialized {
		return false, errors.New("source texture default mips have no PE/loader initialization")
	}
	return p.texturePolicy.defaultMips != 0, nil
}

func (p *EffectIssuer) SetSourceTexturePreload(value byte) error {
	if p == nil {
		return errors.New("source texture policy has no process owner")
	}
	p.texturePolicy.mu.Lock()
	defer p.texturePolicy.mu.Unlock()
	if !p.texturePolicy.initialized {
		return errors.New("source texture policy has no PE/loader initialization")
	}
	p.texturePolicy.preload = value
	return nil
}
func (p *EffectIssuer) SetSourceTextureDropPixels(value byte) error {
	if p == nil {
		return errors.New("source texture policy has no process owner")
	}
	p.texturePolicy.mu.Lock()
	defer p.texturePolicy.mu.Unlock()
	if !p.texturePolicy.initialized {
		return errors.New("source texture policy has no PE/loader initialization")
	}
	p.texturePolicy.dropPixels = value
	return nil
}

func (p *EffectIssuer) SetSourceTextureSearchPath(path *string, resolver CurrentSourceTexturePaletteResolver) error {
	if p == nil {
		return errors.New("source texture policy has no process owner")
	}
	var held *string
	if path != nil {
		value := strings.Clone(*path)
		held = &value
	}
	p.texturePolicy.mu.Lock()
	defer p.texturePolicy.mu.Unlock()
	if !p.texturePolicy.initialized {
		return errors.New("source texture policy has no PE/loader initialization")
	}
	p.texturePolicy.searchPath, p.texturePolicy.resolver = held, resolver
	return nil
}

func (p *EffectIssuer) sourceTextureSearchPath() (string, bool, error) {
	if p == nil {
		return "", false, errors.New("source texture policy has no process owner")
	}
	p.texturePolicy.mu.RLock()
	defer p.texturePolicy.mu.RUnlock()
	if !p.texturePolicy.initialized {
		return "", false, errors.New("source texture policy has no PE/loader initialization")
	}
	if p.texturePolicy.searchPath == nil {
		return "", false, nil
	}
	return shaderCString(*p.texturePolicy.searchPath), true, nil
}

func (p *EffectIssuer) SourceTexturePaletteKey(filename string) (string, error) {
	if p == nil {
		return "", errors.New("source texture policy has no process owner")
	}
	p.texturePolicy.mu.RLock()
	if !p.texturePolicy.initialized {
		p.texturePolicy.mu.RUnlock()
		return "", errors.New("source texture policy has no PE/loader initialization")
	}
	nonnull, resolver := p.texturePolicy.searchPath != nil, p.texturePolicy.resolver
	p.texturePolicy.mu.RUnlock()
	filename = shaderCString(filename)
	if nonnull {
		if resolver == nil {
			return "", unsupportedCurrent("no directory resolver for the texture search path")
		}
		return resolver.ResolveSourceTexturePaletteKey(filename, p.sourceTextureSearchPath)
	}

	if len(filename) > 259 {
		filename = filename[:259]
	}
	return strings.Clone(filename), nil
}

func (a *CurrentAssets) SourceTexturePolicyOwner() (*EffectIssuer, error) {
	if a == nil || a.issuer == nil {
		return nil, errors.New("source texture policy has no graphics asset process")
	}
	return a.issuer, nil
}
