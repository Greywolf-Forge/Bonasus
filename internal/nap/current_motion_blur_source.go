// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type CurrentSourceTextureDimensions interface {
	SourceTextureDimensions() (uint32, uint32, error)
}

func (r CurrentSourceTextureReference) Dimensions() (uint32, uint32, error) {
	t, err := r.live()
	if err != nil {
		return 0, 0, err
	}
	if t.resident != nil {
		receiver, ok := t.resident.(CurrentSourceTextureDimensions)
		if !ok {
			return 0, 0, unsupportedCurrent("source resident lacks its physical dimension getters")
		}
		return receiver.SourceTextureDimensions()
	}
	if t.pixels == nil {
		return 0, 0, nil
	}
	if err := t.pixels.valid(); err != nil {
		return 0, 0, err
	}
	if len(t.pixels.value.MipMaps) == 0 {
		return 0, 0, unsupportedCurrent("source pixels have no reached mip0 dimensions")
	}
	mip := t.pixels.value.MipMaps[0]
	return mip.Width, mip.Height, nil
}

func (r CurrentSourceTextureReference) Filename() (string, error) {
	t, err := r.live()
	if err != nil {
		return "", err
	}
	if t.filenamePending {
		return "", unsupportedCurrent("source filename is not completely read")
	}
	if !t.filenameSet {
		return "", nil
	}
	return shaderCString(t.filename), nil
}

func (p *NIFTexturingPropertyRaw) EnsureCurrentBaseMap() (*NIFTextureDescriptorRaw, error) {
	state, err := currentTexturingPropertyState(p)
	if err != nil {
		return nil, err
	}
	if state.terminal || state.mapReplacement != nil {
		return nil, unsupportedCurrent("Base Map requires a live property without pending replacement")
	}
	if state.normalCapacity == 0 || len(p.Textures) == 0 {
		return nil, unsupportedCurrent("Base Map lost its constructor slot0")
	}
	if state.normalHighWater > 0 && p.Textures[0].Enabled {
		d := &p.Textures[0]
		if d.currentMap == nil || d.currentMap.terminal || d.currentSource == nil || d.sourceObserved {
			return nil, unsupportedCurrent("Base Map has no live physical constructor")
		}
		return d, nil
	}

	d := NIFTextureDescriptorRaw{
		Enabled: true, SourceTexture: -1, UVSet: 0, Clamp: 3, Filter: 1,
		currentMap:    &currentTextureMapLifetime{flags: 0x13, flagsKnown: 0x01ff},
		currentSource: new(CurrentTextureSlot),
	}
	p.setAtCurrentNormalMap(0, d)
	return &p.Textures[0], nil
}

func (s *CurrentTree) SelectMotionBlurSourceTexture(root int) (CurrentSourceTextureReference, error) {
	var selected CurrentSourceTextureReference
	if s == nil || !s.valid(root) {
		return selected, errors.New("motion texture selection has no actual root")
	}
	var best uint64
	area := func(ref CurrentSourceTextureReference) (uint64, error) {
		if ref.IsNull() {
			return 0, nil
		}
		w, h, err := ref.Dimensions()
		if err != nil {
			return 0, err
		}
		n := uint64(w) * uint64(h)
		if n > math.MaxInt32 {
			return 0, unsupportedCurrent("source texture area exceeds qualified signed32 comparison")
		}
		return n, nil
	}
	err := s.walkUnitProperties(root, func(id int, node *plotCurrentAV, state *currentUnitProperties) error {
		if node.effectSnapshot || node.effectLifetime == nil || node.effectLifetime.terminal {
			return unsupportedCurrent("motion texture selection requires its live physical AV")
		}
		if !state.physical || !state.linked || state.retired {
			return unsupportedCurrent("motion texture selection requires the linked local property list")
		}
		for _, ref := range state.local {
			kind, err := ref.kind()
			if err != nil {
				return err
			}
			if kind != "NiTexturingProperty" {
				continue
			}
			p, err := (CurrentPropertyReference{ref: ref}).Texturing()
			if err != nil {
				return err
			}
			physical, err := currentTexturingPropertyState(p)
			if err != nil {
				return err
			}
			if physical.terminal || physical.mapReplacement != nil {
				return unsupportedCurrent("motion texture selection reached a retiring/pending property")
			}
			mapSource := func(slot int) (CurrentSourceTextureReference, error) {
				if slot >= int(physical.normalCapacity) || slot >= len(p.Textures) {
					return CurrentSourceTextureReference{}, unsupportedCurrent("motion texture selection lost its physical Map array")
				}
				d := p.Textures[slot]
				if !d.Enabled {
					return CurrentSourceTextureReference{}, nil
				}
				return d.CurrentSourceTexture()
			}
			base, err := mapSource(0)
			if err != nil {
				return err
			}
			var decal CurrentSourceTextureReference

			if physical.normalHighWater != 6 {
				decal, err = mapSource(6)
				if err != nil {
					return err
				}
			}
			ba, err := area(base)
			if err != nil {
				return err
			}
			da, err := area(decal)
			if err != nil {
				return err
			}
			candidate, size := decal, da
			if ba > da {
				candidate, size = base, ba
			}
			if size > best {
				selected, best = candidate, size
			}
		}
		return nil
	})
	return selected, err
}
