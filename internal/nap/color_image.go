package nap

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"
	"math/bits"
	"strings"

	"bonasusx5/internal/assets"
)

type RasterAsset struct {
	AssetRef
	Levels []*image.NRGBA
}

func LoadRaster(c *assets.Catalog, path string) (*RasterAsset, error) {
	raw, ref, e := sourceBytes(c, path)
	if e != nil {
		return nil, e
	}
	result := &RasterAsset{AssetRef: ref}
	if strings.HasSuffix(strings.ToLower(path), ".tga") {
		img, e := DecodeColorTGA(raw, math.MaxInt64)
		if e != nil {
			return nil, e
		}
		result.Levels = []*image.NRGBA{img}
		return result, nil
	}
	head, e := ParseDDSHeader(raw)
	if e != nil {
		return nil, fmt.Errorf("%s: %w", path, e)
	}
	if head.Caps2 != 0 || head.Depth > 1 {
		return nil, fmt.Errorf("%s is not a 2D texture", path)
	}
	n := head.Levels()
	if n == 0 || n > uint32(bits.Len32(max(head.Width, head.Height))) {
		return nil, errors.New("invalid DDS levels")
	}
	blocks := 0
	switch head.FourCC {
	case "DXT1":
		blocks = 8
	case "DXT3", "DXT5":
		blocks = 16
	case "":
		if head.directColorBytes() == 0 {
			return nil, errors.New("unsupported uncompressed DDS color layout")
		}
	default:
		return nil, fmt.Errorf("unsupported DDS color format %q", head.FourCC)
	}
	_, head, e = ReadDDS2D(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		return nil, fmt.Errorf("%s: %w", path, e)
	}
	data := head.Blocks(raw)
	w, h := head.Width, head.Height

	type level struct {
		w, h int
		data []byte
	}
	var levels []level
	for range n {
		if uint64(w) > uint64(math.MaxInt)/4/uint64(h) {
			return nil, errors.New("DDS pixel buffer exceeds address space")
		}
		size := uint64(w) * uint64(h) * uint64(head.directColorBytes())
		if blocks != 0 {
			size = ((uint64(w) + 3) / 4) * ((uint64(h) + 3) / 4) * uint64(blocks)
		}
		if size > uint64(len(data)) {
			return nil, errors.New("truncated DDS color level")
		}
		levels = append(levels, level{int(w), int(h), data[:int(size)]})
		data = data[int(size):]
		w, h = max(1, w/2), max(1, h/2)
	}
	if len(data) != 0 {
		return nil, errors.New("DDS color level inventory has trailing bytes")
	}
	for _, l := range levels {
		var img *image.NRGBA
		if blocks == 0 {
			pixels, err := head.DecodeRGBA(l.data)
			if err != nil {
				return nil, err
			}
			img = &image.NRGBA{Pix: pixels, Stride: l.w * 4, Rect: image.Rect(0, 0, l.w, l.h)}
		} else {
			img = image.NewNRGBA(image.Rect(0, 0, l.w, l.h))
			compressed := l.data
			for y := 0; y < l.h; y += 4 {
				for x := 0; x < l.w; x += 4 {
					unpackBlock(img, x, y, head.FourCC, compressed[:blocks])
					compressed = compressed[blocks:]
				}
			}
		}
		result.Levels = append(result.Levels, img)
	}
	return result, nil
}

func (h DDSHeader) directColor32() bool {
	return h.RGBBitCount == 32 && h.GMask == 0xff00 && (h.RMask == 0xff || h.RMask == 0xff0000) &&
		h.BMask == (0xff00ff^h.RMask) && (h.AMask == 0 || h.AMask == 0xff000000) &&
		(h.PixelFormatFlags == 0x41 || h.PixelFormatFlags == 0x40)
}

func (h DDSHeader) CopyRGBA32(dst, src []byte) {
	copy(dst, src)
	for at := 0; at < len(src); at += 4 {
		if h.RMask == 0xff0000 {
			dst[at], dst[at+2] = dst[at+2], dst[at]
		}
		if h.AMask == 0 {
			dst[at+3] = 255
		}
	}
}

func unpackBlock(img *image.NRGBA, x, y int, format string, block []byte) {
	data := block[len(block)-8:]
	left, right := binary.LittleEndian.Uint16(data), binary.LittleEndian.Uint16(data[2:])
	colors := sourceBCPalette(left, right, format != "DXT1")
	cs := binary.LittleEndian.Uint32(data[4:])
	var alpha [8]byte
	var ab uint64
	if format != "DXT1" {
		ab = binary.LittleEndian.Uint64(block)
	}
	if format == "DXT3" {
		a, b := rgb565(left), rgb565(right)
		colors[0], colors[1] = a, b
		for n := range 3 {
			colors[2][n] = byte((2*uint32(a[n]) + uint32(b[n])) / 3)
			colors[3][n] = byte((uint32(a[n]) + 2*uint32(b[n])) / 3)
		}
	} else if format == "DXT5" {
		a, b := int(block[0]), int(block[1])
		alpha[0], alpha[1] = byte(a), byte(b)
		d := 7
		if a <= b {
			d = 5
			alpha[7] = 255
		}
		for n := 1; n < d; n++ {
			alpha[n+1] = byte(((d-n)*a + n*b + 1) / d)
		}
		ab >>= 16
	}
	for dy := 0; dy < 4 && y+dy < img.Rect.Dy(); dy++ {
		for dx := 0; dx < 4 && x+dx < img.Rect.Dx(); dx++ {
			n := uint(4*dy + dx)
			c := colors[(cs>>(2*n))&3]
			switch format {
			case "DXT3":
				c[3] = byte((ab>>(4*n))&15) * 17
			case "DXT5":
				c[3] = alpha[(ab>>(3*n))&7]
			}
			at := (y+dy)*img.Stride + (x+dx)*4
			copy(img.Pix[at:at+4], c[:])
		}
	}
}

func sourceBCPalette(left, right uint16, opaque bool) [4][4]byte {
	channels := func(v uint16) [3]int { return [3]int{int(v >> 11), int((v >> 5) & 63), int(v & 31)} }
	a, b := channels(left), channels(right)
	var c [4][4]byte
	for i := range 3 {
		k, m := 527, 23
		k4, m4, sh4 := 351, 61, 7
		k3, m3, sh3 := 1053, 125, 8
		if i == 1 {
			k, m = 259, 33
			k4, m4, sh4 = 2763, 1039, 11
			k3, m3, sh3 = 4145, 1019, 11
		}
		c[0][i], c[1][i] = byte((a[i]*k+m)>>6), byte((b[i]*k+m)>>6)
		if left > right || opaque {
			c[2][i], c[3][i] = byte(((2*a[i]+b[i])*k4+m4)>>sh4), byte(((a[i]+2*b[i])*k4+m4)>>sh4)
		} else {
			c[2][i] = byte(((a[i]+b[i])*k3 + m3) >> sh3)
		}
	}
	c[0][3], c[1][3], c[2][3] = 255, 255, 255
	if left > right || opaque {
		c[3][3] = 255
	}
	return c
}
