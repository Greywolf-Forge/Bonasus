// SPDX-License-Identifier: MIT
package window

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"
)

const (
	viewportImageRGBA8 = 5
	viewportImageRGBAF = 11
	viewportImageRGBAH = 15
)

type viewportReadbackPixels struct {
	size         image.Point
	sourceFormat int
	format       int
	data         []byte
}

func validViewportReadbackExtent(size image.Point) bool {
	return size.X > 0 && size.Y > 0 && size.X <= math.MaxInt32 && size.Y <= math.MaxInt32 && size.X <= math.MaxInt/16/size.Y
}

func (p viewportReadbackPixels) validate() error {
	if !validViewportReadbackExtent(p.size) {
		return errors.New("invalid viewport readback extent")
	}
	wantFormat, bytesPerPixel := viewportImageRGBA8, 4
	if p.sourceFormat == viewportImageRGBAH || p.sourceFormat == viewportImageRGBAF {
		wantFormat, bytesPerPixel = viewportImageRGBAF, 16
	}
	if p.sourceFormat < 0 || p.format != wantFormat || len(p.data) != p.size.X*p.size.Y*bytesPerPixel {
		return errors.New("invalid viewport readback format or packed plane")
	}
	return nil
}

func (p viewportReadbackPixels) rgba() (*image.NRGBA, error) {
	if err := p.validate(); err != nil {
		return nil, err
	}
	img := image.NewNRGBA(image.Rectangle{Max: p.size})
	if p.format == viewportImageRGBA8 {
		copy(img.Pix, p.data)
		return img, nil
	}
	for i := range img.Pix {
		v := float64(math.Float32frombits(binary.LittleEndian.Uint32(p.data[i*4 : i*4+4])))
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("viewport readback component %d is not finite", i)
		}
		v = max(0, min(1, v))
		img.Pix[i] = uint8(math.Floor(v*255 + 0.5))
	}
	return img, nil
}
