// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

func currentMotionRoundInteger(value float64) (int64, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, unsupportedCurrent("motion pixel rounding reached nonfinite source")
	}
	whole, fraction := math.Modf(value)
	if fraction < -0.5 {
		whole = pc24.Sub(whole, 1)
	} else if fraction > .5 {
		whole = pc24.Add(whole, 1)
	}
	if whole < -0x1p63 || whole >= 0x1p63 {
		return 0, unsupportedCurrent("motion pixel rounding exceeds host-qualified FISTP range")
	}
	return int64(whole), nil
}
func currentMotionRoundByte(value float64) (byte, error) {
	integer, err := currentMotionRoundInteger(value)
	return byte(integer), err
}

func motionBlurDimension(value, divisor uint32) (uint32, error) {
	if value == 0 || divisor == 0 {
		return 0, unsupportedCurrent("motion resize reached zero dimension/divisor")
	}
	for value%divisor != 0 {

		if value > math.MaxUint32/2 {
			return 0, unsupportedCurrent("motion resize exceeds host-qualified32-bit doubling")
		}
		value *= 2
	}
	return value, nil
}

func resizeMotionBlurRGB24(source *CurrentPixelData, maskWidth, maskHeight uint32) (*CurrentPixelData, error) {
	if err := source.valid(); err != nil {
		return nil, err
	}
	v := source.value
	if v.Format != 0 || v.BytesPerPixel != 3 || len(v.MipMaps) == 0 {
		return nil, unsupportedCurrent("motion resize requires actual RGB24 pixels")
	}
	width, height := v.MipMaps[0].Width, v.MipMaps[0].Height
	w, err := motionBlurDimension(width, maskWidth)
	if err != nil {
		return nil, err
	}
	h, err := motionBlurDimension(height, maskHeight)
	if err != nil {
		return nil, err
	}
	if w == width && h == height {
		if err := source.Retain(); err != nil {
			return nil, err
		}
		return source, nil
	}
	texels := uint64(w) * uint64(h)
	if texels > math.MaxUint32/3 || texels > uint64(math.MaxInt)/3 {
		return nil, unsupportedCurrent("motion resized pixels exceed host-qualified32-bit allocation")
	}
	sourceEnd := uint64(v.MipMaps[0].Offset) + uint64(width)*uint64(height)*3
	if !source.sourcePixelsKnown() || sourceEnd > uint64(v.BytesPerFace) || sourceEnd > uint64(len(v.Pixels)) {
		return nil, unsupportedCurrent("motion resize lacks its complete source mip0")
	}
	input := v.Pixels[uint64(v.MipMaps[0].Offset):sourceEnd]
	out := currentRGBPixelValue(false)
	out.Faces, out.BytesPerFace = 1, uint32(texels*3)
	out.MipMaps = []NIFMipMap{{Width: w, Height: h}}
	out.Pixels = make([]byte, int(texels*3))
	rx := float32(pc24.Div(float64(width), float64(w)))
	ry := float32(pc24.Div(float64(height), float64(h)))
	kernel := [3][3]float32{{1, .75, .25}, {.75, .35, .12}, {.25, .12, .05}}
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	for x := uint32(0); x < w; x++ {
		for y := uint32(0); y < h; y++ {
			cy := float32(pc24.Mul(float64(y), float64(ry)))
			cx := float32(pc24.Mul(float64(x), float64(rx)))
			for c := 0; c < 3; c++ {
				sy, err := currentMotionRoundInteger(float64(cy))
				if err != nil {
					return nil, err
				}
				sx, err := currentMotionRoundInteger(float64(cx))
				if err != nil {
					return nil, err
				}
				sum, weights := float64(0), float64(0)
				for dx := -2; dx <= 2; dx++ {
					for dy := -2; dy <= 2; dy++ {
						ix, iy := sx+int64(dx), sy+int64(dy)
						if ix < 0 || iy < 0 || ix >= int64(width) || iy >= int64(height) {
							continue
						}
						weight := float64(kernel[abs(dy)][abs(dx)])
						weights = pc24.Add(weights, weight)
						value := input[(iy*int64(width)+ix)*3+int64(c)]
						sum = pc24.Add(sum, pc24.Mul(float64(value), weight))
					}
				}
				if weights == 0 {
					return nil, unsupportedCurrent("motion resize reached no physical input samples")
				}

				value, err := currentMotionRoundByte(pc24.Div(sum, weights))
				if err != nil {
					return nil, err
				}
				out.Pixels[(uint64(y)*uint64(w)+uint64(x))*3+uint64(c)] = value
			}
		}
	}
	return NewCurrentPixelData(out)
}

func blurCurrentRGB24(source, mask *CurrentPixelData) (*CurrentPixelData, error) {
	if err := source.valid(); err != nil {
		return nil, err
	}
	if err := mask.valid(); err != nil {
		return nil, err
	}
	v, m := source.value, mask.value
	if v.Format != 0 || v.BytesPerPixel != 3 || len(v.MipMaps) == 0 || m.Format != 2 || m.BytesPerPixel != 1 || m.BitsPerPixel != 8 || len(m.MipMaps) == 0 {
		return nil, unsupportedCurrent("motion blur requires actual RGB24 and P8 mask owners")
	}
	if mask.palette == nil {
		return nil, unsupportedCurrent("motion P8 mask has no physical Palette")
	}
	if err := mask.palette.valid(); err != nil {
		return nil, err
	}
	width, height := v.MipMaps[0].Width, v.MipMaps[0].Height
	mw, mh := m.MipMaps[0].Width, m.MipMaps[0].Height
	if width == 0 || height == 0 || mw == 0 || mh == 0 || width%mw != 0 || height%mh != 0 {
		return nil, unsupportedCurrent("motion blur dimensions have not reached mask divisibility")
	}
	if m.Faces != 1 || uint64(m.MipMaps[0].Offset)+uint64(mw)*uint64(mh) > uint64(len(m.Pixels)) {
		return nil, unsupportedCurrent("motion blur mask index bytes are incomplete")
	}
	texels := uint64(width) * uint64(height)
	if texels > math.MaxUint32/4 || texels > uint64(math.MaxInt)/4 {
		return nil, unsupportedCurrent("motion RGBA output exceeds host-qualified32-bit allocation")
	}
	out := currentRGBPixelValue(true)
	out.Faces, out.BytesPerFace = 1, uint32(texels*4)
	out.MipMaps = []NIFMipMap{{Width: width, Height: height}}
	out.Pixels = make([]byte, int(texels*4))
	var weights [15][3]float32
	inv45 := float64(math.Float32frombits(0x3cb60b61))
	for j := range 15 {
		for k := range 3 {
			dx, dy := math.Abs(pc24.Sub(float64(j), 7)), math.Abs(pc24.Sub(float64(k), 3))
			weights[j][k] = float32(pc24.Sub(1, pc24.Mul(pc24.Mul(dx, dy), inv45)))
		}
	}
	scaleX, scaleY := width/mw, height/mh
	for x := int64(0); x < int64(width); x++ {
		for y := int64(0); y < int64(height); y++ {
			sumW, sumR, sumG, sumB := float64(0), float64(0), float64(0), float64(0)
			for sx := x - 7; sx < x+7; sx++ {
				for sy := y - 1; sy < y+1; sy++ {
					if sx < 0 || sx > int64(width) || sy < 0 || sy > int64(height) {
						continue
					}
					at := uint64(v.MipMaps[0].Offset) + uint64(3*(sy*int64(width)+sx))
					if at > math.MaxUint32 {
						return nil, unsupportedCurrent("motion physical RGB offset exceeds DWORD")
					}
					var rgb [3]byte
					if err := source.ReadPhysicalBytes(uint32(at), rgb[:]); err != nil {
						return nil, err
					}
					weight := float64(weights[sx-x+7][sy-y+1])
					sumW = pc24.Add(sumW, weight)
					sumR = pc24.Add(sumR, pc24.Mul(float64(rgb[0]), weight))
					sumG = pc24.Add(sumG, pc24.Mul(float64(rgb[1]), weight))
					sumB = pc24.Add(sumB, pc24.Mul(float64(rgb[2]), weight))
				}
			}
			if sumW == 0 {
				return nil, errors.New("motion blur reached zero tap weight")
			}

			b32, g32 := float32(sumB), float32(sumG)
			inv32 := float32(pc24.Div(1, sumW))
			r, err := currentMotionRoundByte(pc24.Mul(sumR, float64(inv32)))
			if err != nil {
				return nil, err
			}
			g, err := currentMotionRoundByte(pc24.Mul(float64(g32), float64(inv32)))
			if err != nil {
				return nil, err
			}
			b, err := currentMotionRoundByte(pc24.Mul(float64(b32), float64(inv32)))
			if err != nil {
				return nil, err
			}
			alphaAt := uint64(m.MipMaps[0].Offset) + uint64(uint32(y)/scaleY)*uint64(mw) + uint64(uint32(x)/scaleX)
			at := (uint64(y)*uint64(width) + uint64(x)) * 4
			copy(out.Pixels[at:at+4], []byte{r, g, b, m.Pixels[alphaAt]})
		}
	}
	return NewCurrentPixelData(out)
}

func (a *CurrentAssets) AcquireMotionBlurSourceTexture(tree *CurrentTree, root int, resolveMask func() (string, error)) (result CurrentSourceTextureReference, err error) {
	source, err := tree.SelectMotionBlurSourceTexture(root)
	if err != nil || source.IsNull() {
		return result, err
	}
	name, err := source.Filename()
	if err != nil {
		return result, err
	}
	key := "*** BLUR ***" + name
	result, err = a.AcquireSourceTexture(key, nil, nil, 0)
	if err != nil || !result.IsNull() {
		return result, err
	}
	pixels, err := source.PixelData()
	if err != nil {
		return result, err
	}
	if pixels == nil {
		pixels, err = source.LoadPixelData()
	}
	if err != nil || pixels == nil {
		return result, err
	}
	locals := &CurrentPixelOperationCleanupError{}
	defer func() {
		if err != nil {
			if len(locals.pixels)+len(locals.sources)+len(locals.rawSources) != 0 {
				locals.cause = err
				err = locals
			}
			return
		}
		if cleanup := locals.FinishCleanup(); cleanup != nil {
			locals.cause = cleanup
			err = locals
		}
	}()
	rgb, err := convertCurrentPixelRGB24(pixels)
	if err != nil {
		return result, err
	}
	locals.pixels = append(locals.pixels, rgb)
	if resolveMask == nil {
		return result, unsupportedCurrent("motion source has reached its missing art-path receiver")
	}
	maskPath, err := resolveMask()
	if err != nil {
		return result, err
	}
	maskRef, err := a.AcquireFileSourceTexture(maskPath, nil, 1)
	if err != nil {
		if !maskRef.IsNull() {
			locals.rawSources = append(locals.rawSources, maskRef)
		}
		return result, err
	}
	if maskRef.IsNull() {
		return result, nil
	}
	slot := new(CurrentSourceTextureSlot)
	if err = slot.Set(maskRef); err != nil {
		locals.rawSources = append(locals.rawSources, maskRef)
		return result, err
	}
	locals.sources = append(locals.sources, slot)
	maskPixels, err := maskRef.PixelData()
	if err != nil {
		return result, err
	}
	if maskPixels == nil {
		maskPixels, err = maskRef.LoadPixelData()
	}
	if err != nil || maskPixels == nil {
		return result, err
	}
	if len(maskPixels.value.MipMaps) == 0 {
		return result, unsupportedCurrent("motion mask lacks mip0 dimensions")
	}
	maskMip := maskPixels.value.MipMaps[0]
	resized, err := resizeMotionBlurRGB24(rgb, maskMip.Width, maskMip.Height)
	if err != nil {
		return result, err
	}
	locals.pixels = append(locals.pixels, resized)
	output, err := blurCurrentRGB24(resized, maskPixels)
	if err != nil {
		return result, err
	}
	locals.pixels = append(locals.pixels, output)
	result, err = a.AcquireSourceTexture(key, output, nil, 0)
	if err != nil && !result.IsNull() {
		locals.rawSources = append(locals.rawSources, result)
	}
	return result, err
}
