// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/pc24"
	"errors"
	"math"
)

type globeParameterInputs struct {
	firstKey  func(string) (float32, error)
	landscape func() (GlobeLandscapeSource, error)
	quality   func() (int32, error)
	wrapY     func() (bool, error)
}
type currentGlobeParameters struct {
	curvature                                      float32
	bias, skyHeight, width, height                 float32
	textureWidth, textureHeight, textureHeightPow2 uint32
	terrainSegments, skySegments                   [2]uint32
}

func newGlobeParameters() currentGlobeParameters {

	return currentGlobeParameters{textureWidth: 1024}
}

func globeUnsigned(v uint32) float64 {
	x := float64(int32(v))
	if int32(v) < 0 {
		x = pc24.Add(x, 0x1p32)
	}
	return x
}
func globeSourceExtent(n uint32, spacing, size float32) float32 {
	span := float32(pc24.Mul(pc24.Sub(globeUnsigned(n), 1), float64(spacing)))
	return float32(pc24.Sub(float64(span), float64(size)))
}
func globeTruncateU32(v float64) (uint32, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v >= 0x1p32 {
		return 0, errors.New("Globe extent cannot be represented by its source uint32")
	}
	return uint32(v), nil
}
func (q *currentGlobeParameters) read(curvature float32, p globeParameterInputs) error {
	q.curvature = curvature
	if p.firstKey == nil {
		return unsupportedCurrent("globe settings: first fade key is unavailable")
	}
	bias, err := p.firstKey("GLOBE_LANDSCAPE_BIAS")
	if err != nil {
		return err
	}
	q.bias = bias
	sky, err := p.firstKey("GLOBE_SKY_HEIGHT")
	if err != nil {
		return err
	}
	q.skyHeight = float32(pc24.Add(float64(sky), float64(bias)))
	if p.landscape == nil {
		return unsupportedCurrent("globe settings: terrain is unavailable")
	}
	source, err := p.landscape()
	if err != nil {
		return err
	}
	q.width = globeSourceExtent(source.GridX, source.SpacingX, source.PlotSize)
	q.height = globeSourceExtent(source.GridY, source.SpacingY, source.PlotSize)
	if p.quality == nil {
		return unsupportedCurrent("globe settings: profile quality is unavailable")
	}
	quality, err := p.quality()
	if err != nil {
		return err
	}
	if quality == 0 {
		q.textureWidth = 2048
	} else {
		quality, err = p.quality()
		if err != nil {
			return err
		}
		if quality == 1 {
			q.textureWidth = 1024
		} else {
			quality, err = p.quality()
			if err != nil {
				return err
			}
			if quality == 2 {
				q.textureWidth = 512
			}
		}
	}
	h, err := globeTruncateU32(pc24.Div(pc24.Mul(globeUnsigned(q.textureWidth), float64(q.height)), float64(q.width)))
	if err != nil {
		return err
	}
	q.textureHeight = h
	ceil := h - 1
	ceil |= ceil >> 1
	ceil |= ceil >> 2
	ceil |= ceil >> 4
	ceil |= ceil >> 8
	ceil |= ceil >> 16
	q.textureHeightPow2 = min(q.textureWidth, ceil+1)

	source, err = p.landscape()
	if err != nil {
		return err
	}
	x := min(max(source.GridY>>4, uint32(60)), uint32(150))
	if p.wrapY == nil {
		return unsupportedCurrent("globe settings: vertical map wrapping is unavailable")
	}
	wy, err := p.wrapY()
	if err != nil {
		return err
	}
	if x&1 != globeBoolWord(wy) {
		x++
	}
	q.terrainSegments[0] = x
	y, err := globeTruncateU32(pc24.Div(pc24.Mul(globeUnsigned(h), float64(x)), globeUnsigned(q.textureWidth)))
	if err != nil {
		return err
	}
	wy, err = p.wrapY()
	if err != nil {
		return err
	}
	if y&1 == globeBoolWord(wy) {
		y++
	}
	q.terrainSegments[1] = y
	wy, err = p.wrapY()
	if err != nil {
		return err
	}
	sx := uint32(60)
	if wy {
		sx = 61
	}
	sy, err := globeTruncateU32(pc24.Div(pc24.Mul(globeUnsigned(h), float64(sx)), globeUnsigned(q.textureWidth)))
	if err != nil {
		return err
	}
	if sy&1 == globeBoolWord(wy) {
		sy++
	}
	q.skySegments = [2]uint32{sx, sy}
	return nil
}
func globeBoolWord(v bool) uint32 {
	if v {
		return 1
	}
	return 0
}
