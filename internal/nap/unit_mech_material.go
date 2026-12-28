// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/pc24"
)

type UnitPrimaryColor struct {
	observed                               bool
	visualOwner, playerColor, primaryColor int
	rgba                                   [4]float32
	packed                                 uint32
}

func ObserveUnitPrimaryColor(visualOwner, playerColor, primaryColor int, rgba [4]float32) (UnitPrimaryColor, error) {
	if visualOwner < 0 || playerColor < 0 || primaryColor < 0 {
		return UnitPrimaryColor{}, errors.New("Unit primary color lacks its SDK identities")
	}
	var values [4]uint8
	for i, value := range rgba {
		if !finite32(value) {
			return UnitPrimaryColor{}, errors.New("nonfinite Unit primary color")
		}
		scaled := pc24.Mul(float64(value), 255)
		if scaled < -2147483648 || scaled > 2147483647 {
			return UnitPrimaryColor{}, errors.New("Unit primary color exceeds qualified integer conversion")
		}
		values[i] = uint8(int32(math.Trunc(scaled)))
	}
	return UnitPrimaryColor{
		observed: true, visualOwner: visualOwner, playerColor: playerColor, primaryColor: primaryColor,
		rgba: rgba, packed: uint32(values[3])<<24 | uint32(values[0])<<16 | uint32(values[1])<<8 | uint32(values[2]),
	}, nil
}

func (c UnitPrimaryColor) RGBA() ([4]float32, bool)   { return c.rgba, c.observed }
func (c UnitPrimaryColor) PackedARGB() (uint32, bool) { return c.packed, c.observed }

type UnitMechNonShaderMaterial struct {
	Detail, Decal         NIFTextureDescriptorRaw
	DetailFile, DecalFile string
	PackedColor           uint32
	TextureFactor         [4]float32
}

func PrepareUnitMechNonShader(shape *RestShape, color UnitPrimaryColor) (UnitMechNonShaderMaterial, error) {
	var out UnitMechNonShaderMaterial
	if shape == nil || shape.Shader != "TCiv4MechNonShader" {
		return out, errors.New("Unit material requires its TCiv4MechNonShader request")
	}

	if shape.ShaderImplementation != -1 {
		return out, fmt.Errorf("Unit MechNonShader implementation %d is unqualified", shape.ShaderImplementation)
	}
	if !color.observed {
		return out, errors.New("Unit MechNonShader lacks an observed primary RGBA")
	}

	if shape.Specular != nil && shape.Specular.Flags&1 != 0 {
		return out, errors.New("Unit MechNonShader needs fixed-function specular")
	}

	if shape.Texturing == nil || len(shape.Texturing.Textures) <= 6 || len(shape.TextureFiles) <= 6 {
		return out, errors.New("Unit MechNonShader lacks physical DETAIL2/DECAL6")
	}
	if len(shape.Data.UVSets) == 0 || len(shape.Data.UVSets[0]) != len(shape.Positions) {
		return out, errors.New("Unit MechNonShader lacks its actual TEXCOORD0 stream")
	}
	for _, slot := range []int{2, 6} {
		d := shape.Texturing.Textures[slot]
		if !d.Enabled || d.SourceTexture < 0 || shape.TextureFiles[slot] == "" {
			return out, fmt.Errorf("Unit MechNonShader lacks physical texture slot %d", slot)
		}
	}
	out.Detail, out.Decal = shape.Texturing.Textures[2], shape.Texturing.Textures[6]
	out.DetailFile, out.DecalFile = shape.TextureFiles[2], shape.TextureFiles[6]

	out.Detail.UVSet, out.Decal.UVSet = 0, 0
	out.Detail.Clamp, out.Decal.Clamp = 3, 3
	out.Detail.Filter, out.Decal.Filter = 2, 2
	out.Detail.HasTransform = false
	if out.Decal.HasTransform {
		t := out.Decal.Transform
		if t.Method > 1 {
			return UnitMechNonShaderMaterial{}, fmt.Errorf("Unit MechNonShader DECAL method %d is unqualified", t.Method)
		}
		for _, v := range []float32{t.Offset.X, t.Offset.Y, t.Scale.X, t.Scale.Y, t.Rotation, t.Origin.X, t.Origin.Y} {
			if !finite32(v) {
				return UnitMechNonShaderMaterial{}, errors.New("nonfinite Unit MechNonShader DECAL transform")
			}
		}
	}
	out.PackedColor = color.packed
	out.TextureFactor = [4]float32{
		float32(uint8(color.packed>>16)) / 255, float32(uint8(color.packed>>8)) / 255,
		float32(uint8(color.packed)) / 255, float32(uint8(color.packed>>24)) / 255,
	}
	return out, nil
}
