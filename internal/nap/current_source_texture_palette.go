// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"strings"
)

type currentSourceTexturePalette struct {
	issuer     *EffectIssuer
	entries    map[string]*currentSourceTexture
	references uint32
	game       bool
	retired    bool
}

func newCurrentSourceTexturePalette(issuer *EffectIssuer, seed bool) (*currentSourceTexturePalette, error) {
	if issuer == nil {
		return nil, errors.New("SOURCE texture palette requires its process issuer")
	}
	p := &currentSourceTexturePalette{issuer: issuer, entries: make(map[string]*currentSourceTexture)}
	if !seed {
		return p, nil
	}
	issuer.textureMu.Lock()
	defer issuer.textureMu.Unlock()
	for ref := issuer.textureHead; !ref.IsNull(); ref = ref.processLinks().processNext {

		t := ref.source
		if t == nil {
			continue
		}
		if !t.filenameSet {
			return p, unsupportedCurrent("SOURCE palette seed reached a texture with NULL filename")
		}

		p.entries[strings.Clone(shaderCString(t.filename))] = t
	}
	return p, nil
}

func (p *currentSourceTexturePalette) live() error {
	if p == nil || p.issuer == nil || p.retired {
		return errors.New("SOURCE texture palette has no live physical owner")
	}
	return nil
}

func (p *currentSourceTexturePalette) retain() error {
	if err := p.live(); err != nil {
		return err
	}

	p.references++
	return nil
}

func (p *currentSourceTexturePalette) release() error {
	if p == nil {
		return errors.New("SOURCE texture palette release has NULL receiver")
	}
	if p.retired {
		return errors.New("SOURCE texture palette was already destroyed")
	}
	if p.references == 0 {
		return errors.New("SOURCE texture palette has no owning reference")
	}
	p.references--
	if p.references != 0 {
		return nil
	}

	clear(p.entries)
	p.retired = true
	return nil
}

func setCurrentSourceTexturePalette(slot **currentSourceTexturePalette, next *currentSourceTexturePalette) error {
	if slot == nil {
		return errors.New("SOURCE texture palette assignment has no owning slot")
	}
	if *slot == next {
		return nil
	}
	if next != nil {
		if err := next.live(); err != nil {
			return err
		}
	}
	if *slot != nil {
		if err := (*slot).release(); err != nil {
			return err
		}
	}
	*slot = next
	if next != nil {
		return next.retain()
	}
	return nil
}

func (p *EffectIssuer) installSourceTexturePalette(next *currentSourceTexturePalette) error {
	if p == nil {
		return errors.New("SOURCE palette install has no process issuer")
	}
	if next != nil && next.issuer != p {
		return errors.New("SOURCE palette install crosses process owners")
	}
	return setCurrentSourceTexturePalette(&p.currentSourcePalette, next)
}

func (p *currentSourceTexturePalette) lookup(key string) (*currentSourceTexture, error) {
	if err := p.live(); err != nil {
		return nil, err
	}
	return p.entries[shaderCString(key)], nil
}

func (p *currentSourceTexturePalette) insert(key string, texture *currentSourceTexture) error {
	if err := p.live(); err != nil {
		return err
	}
	if texture != nil && texture.processIssuer != p.issuer {
		return errors.New("SOURCE palette insertion crosses process owners")
	}

	p.entries[strings.Clone(shaderCString(key))] = texture
	return nil
}

func (p *currentSourceTexturePalette) remove(key string, texture *currentSourceTexture) error {
	if err := p.live(); err != nil {
		return err
	}
	key = shaderCString(key)

	if p.entries[key] == texture {
		delete(p.entries, key)
	}
	return nil
}

func (p *EffectIssuer) insertCurrentSourceTexture(key string, texture *currentSourceTexture) error {
	if p == nil || p.currentSourcePalette == nil {
		return unsupportedCurrent("SOURCE texture insert reached a NULL current palette")
	}
	return p.currentSourcePalette.insert(key, texture)
}

func (p *EffectIssuer) removeCurrentSourceTexture(key string, texture *currentSourceTexture) error {
	if p == nil || p.currentSourcePalette == nil {
		return unsupportedCurrent("SOURCE texture removal reached a NULL current palette")
	}
	return p.currentSourcePalette.remove(key, texture)
}
