// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/lsystem"
)

type SkinPaletteRenderer interface {
	SkinPaletteEpoch() (uint32, error)
	SetSkinPaletteScaleRequired(bool) error
}

type SkinPaletteRequest struct {
	World      *lsystem.DefinitionTransform
	Format     uint32
	Transpose  bool
	BoneMatrix bool
}

type SkinPaletteStatus uint8

const (
	SkinPaletteUnknown SkinPaletteStatus = iota
	SkinPaletteReady
	SkinPaletteReleased
)

type SkinPaletteView struct {
	cache  *currentSkinCache
	borrow CurrentSkinRendererBorrow
}

func (v SkinPaletteView) Admit() error { return v.borrow.Admit() }

func (v SkinPaletteView) Status() SkinPaletteStatus {
	if v.cache == nil {
		return SkinPaletteUnknown
	}
	if v.cache.palette != nil && v.cache.palette.released {
		return SkinPaletteReleased
	}
	if !v.cache.complete {
		return SkinPaletteUnknown
	}
	return SkinPaletteReady
}

func (v SkinPaletteView) Stamp() uint32 {
	if v.cache == nil {
		return ^uint32(0)
	}
	return v.cache.stamp
}
func (v SkinPaletteView) Capacity() uint32 {
	if v.cache == nil {
		return 0
	}
	return v.cache.capacity
}
func (v SkinPaletteView) Format() uint32 {
	if v.cache == nil {
		return 0
	}
	return v.cache.format
}

func (v SkinPaletteView) PaletteWords() ([]uint32, error) {
	if err := v.Admit(); err != nil {
		return nil, err
	}
	if v.Status() != SkinPaletteReady {
		return nil, unsupportedCurrent("Skin palette bytes are unknown or released")
	}
	if v.cache.palette == nil {
		return nil, nil
	}
	return v.cache.palette.words, nil
}

func (v SkinPaletteView) WorldWords() ([]uint32, error) {
	if err := v.Admit(); err != nil {
		return nil, err
	}
	if v.Status() != SkinPaletteReady {
		return nil, unsupportedCurrent("Skin palette world bytes are unknown or released")
	}
	if v.cache.world == nil {
		return nil, nil
	}
	if v.cache.world.released {
		return nil, unsupportedCurrent("Skin palette world allocation was released")
	}
	return v.cache.world.words, nil
}

func (s *CurrentTree) PrepareSkinPalette(handle *CurrentSkinInstance, renderer SkinPaletteRenderer, request *SkinPaletteRequest) (SkinPaletteView, error) {

	if s == nil || handle == nil || s.skins[handle] == nil {
		return SkinPaletteView{}, errors.New("Skin palette handle is outside the applied owner's bank")
	}
	borrow, err := s.SkinRendererBorrow(handle)
	if err != nil {
		return SkinPaletteView{}, err
	}
	state := s.skins[handle]
	return prepareCurrentSkinPalette(borrow, state.cache, state, renderer, request)
}

func prepareCurrentSkinPalette(borrow CurrentSkinRendererBorrow, cache *currentSkinCache, read currentSkinPaletteReadOperands, renderer SkinPaletteRenderer, request *SkinPaletteRequest) (SkinPaletteView, error) {
	if err := borrow.Admit(); err != nil {
		return SkinPaletteView{}, err
	}
	if cache == nil {
		return SkinPaletteView{}, errors.New("Skin palette has no constructed physical cache")
	}
	view := SkinPaletteView{cache: cache, borrow: borrow}
	err := fillCurrentSkinPaletteOperands(cache, read, renderer, request, currentSkinPaletteGoStorage{})
	return view, err
}
