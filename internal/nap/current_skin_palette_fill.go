// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/lsystem"
)

func fillCurrentSkinPalette(state *currentSkinState, renderer SkinPaletteRenderer, request *SkinPaletteRequest, storage currentSkinPaletteStorage) error {
	if state == nil {
		return errors.New("Skin palette requires its constructed cache and actual renderer")
	}
	return fillCurrentSkinPaletteOperands(state.cache, state, renderer, request, storage)
}

func fillCurrentSkinPaletteOperands(cache *currentSkinCache, read currentSkinPaletteReadOperands, renderer SkinPaletteRenderer, request *SkinPaletteRequest, storage currentSkinPaletteStorage) error {
	if cache == nil || renderer == nil {
		return errors.New("Skin palette requires its constructed cache and actual renderer")
	}
	epoch, err := renderer.SkinPaletteEpoch()
	if err != nil {
		return err
	}
	if cache.stamp == epoch {
		return nil
	}
	epoch, err = renderer.SkinPaletteEpoch()
	if err != nil {
		return err
	}
	cache.stamp = epoch
	cache.complete = false
	if request == nil {
		return unsupportedCurrent("Skin palette miss requires its reached program arguments")
	}
	if read == nil || read.skinCPUData() == nil {
		return unsupportedCurrent("Skin palette miss reached a null SkinData pointer")
	}
	count := read.skinPaletteBoneCount()
	format, transpose := request.Format, request.Transpose
	if format == 3 {
		transpose = true
	}
	if count > cache.capacity || format != cache.format {

		storage.release(cache.palette)
		bytes, err := skinPaletteAllocationBytes(count, format)
		if err != nil {
			return err
		}
		palette, err := storage.allocate(bytes)
		if err != nil {
			return err
		}
		if err := currentSkinPaletteAllocation(palette, bytes); err != nil {
			return err
		}
		if format == 4 {
			for index := uint32(0); index < count; index++ {
				base := int(index) * 16
				initializeSkinPaletteTail(palette.words[base:base+16], transpose)
			}
		}
		cache.capacity = count
		cache.format = format
		cache.palette = palette
	} else if format != 3 && format != 4 {
		return unsupportedCurrent("Skin palette format %d has no qualified packer", format)
	}

	if frozen, ok := read.(*currentSkinPaletteFrozenOperands); ok && frozen.copyRows3(cache.palette, request) {
		return finishSkinPalette(cache, renderer, frozen.rows3.scaled)
	}
	b, scaleRequired, err := skinPaletteBasis(read, request)
	if err != nil {
		return err
	}
	if request.BoneMatrix {
		if cache.world == nil {
			world, err := storage.allocate(64)
			if err != nil {
				return err
			}
			if err := currentSkinPaletteAllocation(world, 64); err != nil {
				return err
			}
			cache.world = world
			initializeSkinPaletteTail(cache.world.words, false)
		}
		if cache.world.released || len(cache.world.words) < 16 {
			return unsupportedCurrent("Skin palette reached an unavailable retained global allocation")
		}
		if err := packSkinPalette4(cache.world.words, b, false); err != nil {
			return err
		}
	}
	scaleRequired, err = writeSkinPaletteBones(cache.palette, read, count, b, format, transpose, request.BoneMatrix, scaleRequired)
	if err != nil {
		return err
	}
	return finishSkinPalette(cache, renderer, scaleRequired)
}

func skinPaletteBasis(read currentSkinPaletteReadOperands, request *SkinPaletteRequest) (lsystem.DefinitionTransform, bool, error) {
	root, err := read.skinCPURootWorld()
	if err != nil {
		return lsystem.DefinitionTransform{}, false, err
	}
	inverse, err := lsystem.InverseInstanceTransform(root, lsystem.DefinitionPrecision24)
	if err != nil {
		return lsystem.DefinitionTransform{}, false, fmt.Errorf("Skin palette root inverse: %w", err)
	}
	a, err := lsystem.ComposeInstanceTransform(skinCPUTransform(read.skinCPUData().Transform), inverse, lsystem.DefinitionPrecision24)
	if err != nil {
		return lsystem.DefinitionTransform{}, false, fmt.Errorf("Skin palette Data/inverse: %w", err)
	}
	if request.World == nil {
		return lsystem.DefinitionTransform{}, false, unsupportedCurrent("Skin palette reached a null explicit Geometry World")
	}
	b, err := lsystem.ComposeInstanceTransform(*request.World, a, lsystem.DefinitionPrecision24)
	if err != nil {
		return lsystem.DefinitionTransform{}, false, fmt.Errorf("Skin palette Geometry/A: %w", err)
	}
	scaleRequired := skinPaletteScaleRequired(a.Scale)
	return b, scaleRequired, nil
}

func writeSkinPaletteBones(palette *currentSkinPaletteBuffer, read currentSkinPaletteReadOperands, count uint32, b lsystem.DefinitionTransform, format uint32, transpose, boneMatrix, scaleRequired bool) (bool, error) {

	for index := uint32(0); index < count; index++ {
		if uint64(index) >= uint64(read.skinCPUBoneCount()) {
			return false, unsupportedCurrent("Skin palette bone %d reached a null/short AV pointer array", index)
		}
		world, err := read.skinCPUBoneWorld(int(index))
		if err != nil {
			return false, fmt.Errorf("Skin palette bone %d World: %w", index, err)
		}
		if uint64(index) >= uint64(len(read.skinCPUData().Bones)) {
			return false, unsupportedCurrent("Skin palette bone %d reached a null/short Data record pointer", index)
		}
		combined, err := lsystem.ComposeInstanceTransform(world, skinCPUTransform(read.skinCPUData().Bones[index].Transform), lsystem.DefinitionPrecision24)
		if err != nil {
			return false, fmt.Errorf("Skin palette bone %d World/bind: %w", index, err)
		}
		if skinPaletteScaleRequired(world.Scale) {
			scaleRequired = true
		}
		if !boneMatrix {
			combined, err = lsystem.ComposeInstanceTransform(b, combined, lsystem.DefinitionPrecision24)
			if err != nil {
				return false, fmt.Errorf("Skin palette bone %d B/C: %w", index, err)
			}
		}
		if palette == nil || palette.released {
			return false, unsupportedCurrent("Skin palette bone %d reached an unavailable allocation", index)
		}
		stride := uint64(format) * 4
		start := uint64(index) * stride
		if start+stride > uint64(len(palette.words)) {
			return false, unsupportedCurrent("Skin palette bone %d exceeds its actual allocation", index)
		}
		words := palette.words[int(start):int(start+stride)]
		if format == 4 {
			err = packSkinPalette4(words, combined, transpose)
		} else {
			err = packSkinPalette3(words, combined)
		}
		if err != nil {
			return false, fmt.Errorf("Skin palette bone %d packing: %w", index, err)
		}
	}
	return scaleRequired, nil
}

func finishSkinPalette(cache *currentSkinCache, renderer SkinPaletteRenderer, scaleRequired bool) error {
	if err := renderer.SetSkinPaletteScaleRequired(scaleRequired); err != nil {
		return err
	}
	cache.complete = true
	return nil
}

func skinPaletteScaleRequired(scale float32) bool {
	return scale < math.Float32frombits(0x3f7d70a4) && scale > math.Float32frombits(0x3f8147ae)
}
