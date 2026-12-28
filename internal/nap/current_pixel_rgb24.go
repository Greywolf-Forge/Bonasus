// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"math"
)

func currentRGBPixelValue(alpha bool) NIFPixelData {
	value := NIFPixelData{Format: 0, Flags: 1, BitsPerPixel: 24, RendererHint: math.MaxUint32, Palette: -1, BytesPerPixel: 3,
		Channels: [4]NIFPixelChannel{
			{Type: 0, Convention: 0, Bits: 8, Signed: true},
			{Type: 1, Convention: 0, Bits: 8, Signed: true},
			{Type: 2, Convention: 0, Bits: 8, Signed: true},
			{Type: 19, Convention: 5, Signed: true},
		}}
	if alpha {
		value.Format, value.BitsPerPixel, value.BytesPerPixel = 1, 32, 4
		value.Channels[3] = NIFPixelChannel{Type: 3, Convention: 0, Bits: 8, Signed: true}
	}
	return value
}

func convertCurrentPixelRGB24(source *CurrentPixelData) (*CurrentPixelData, error) {
	if err := source.valid(); err != nil {
		return nil, err
	}
	v := source.value
	if !source.sourcePixelsKnown() || v.Faces == 0 || len(v.MipMaps) == 0 || v.Tiling != 0 {
		return nil, unsupportedCurrent("RGB24 converter requires complete linear physical pixels")
	}
	if uint64(len(v.Pixels)) != uint64(v.BytesPerFace)*uint64(v.Faces) {
		return nil, errors.New("RGB24 converter source face payload is incomplete")
	}
	target := currentRGBPixelValue(false)
	target.Faces = v.Faces
	offset := uint64(0)
	for _, m := range v.MipMaps {
		texels := uint64(m.Width) * uint64(m.Height)
		if texels > math.MaxUint32/3 {
			return nil, unsupportedCurrent("RGB24 mip exceeds host-qualified32-bit allocation")
		}
		size := texels * 3
		if m.Width == 0 || m.Height == 0 || size > math.MaxUint32 || offset+size > math.MaxUint32 {
			return nil, unsupportedCurrent("RGB24 converter exceeds its host-qualified physical DWORD extent")
		}
		target.MipMaps = append(target.MipMaps, NIFMipMap{Width: m.Width, Height: m.Height, Offset: uint32(offset)})
		offset += size
	}
	total := offset * uint64(v.Faces)
	if total > math.MaxUint32 || total > uint64(math.MaxInt) {
		return nil, unsupportedCurrent("RGB24 converter face array exceeds host-qualified32-bit allocation")
	}
	target.BytesPerFace = uint32(offset)
	target.Pixels = make([]byte, int(total))
	var channel [3]int
	switch v.Format {
	case 0, 1:
		var err error
		channel, err = currentRGBByteChannels(v)
		if err != nil {
			return nil, err
		}
	case 2:
		if v.BitsPerPixel != 8 || v.BytesPerPixel != 1 || v.Channels[0] != (NIFPixelChannel{Type: 16, Convention: 3, Bits: 8, Signed: true}) {
			return nil, unsupportedCurrent("RGB24 converter requires its actual P8 descriptor")
		}
		if source.palette == nil {
			return nil, unsupportedCurrent("RGB24 P8 converter has no physical palette")
		}
		if _, err := source.palette.Observe(); err != nil {
			return nil, err
		}
	case 4, 5, 6:

	default:
		return nil, unsupportedCurrent("RGB24 process converter has no receiver for format%d", v.Format)
	}
	for face := uint32(0); face < v.Faces; face++ {
		for level, mip := range v.MipMaps {
			count := uint64(mip.Width) * uint64(mip.Height)
			need := count * uint64(v.BytesPerPixel)
			if v.Format >= 4 {
				blockBytes := uint64(16)
				if v.Format == 4 {
					blockBytes = 8
				}
				need = ((uint64(mip.Width) + 3) / 4) * ((uint64(mip.Height) + 3) / 4) * blockBytes
			}
			if uint64(mip.Offset)+need > uint64(v.BytesPerFace) {
				return nil, errors.New("RGB24 source mip exceeds its actual face")
			}
			begin := uint64(face)*uint64(v.BytesPerFace) + uint64(mip.Offset)
			input := v.Pixels[begin : begin+need]
			outBegin := uint64(face)*offset + uint64(target.MipMaps[level].Offset)
			output := target.Pixels[outBegin : outBegin+count*3]
			switch v.Format {
			case 0, 1:
				for i := uint64(0); i < count; i++ {
					for c := range 3 {
						output[i*3+uint64(c)] = input[i*uint64(v.BytesPerPixel)+uint64(channel[c])]
					}
				}
			case 2:
				entries := source.palette.value.Entries
				for i, index := range input {
					if int(index) >= len(entries) {
						return nil, unsupportedCurrent("P8 converter reached unknown palette entry")
					}
					copy(output[i*3:i*3+3], entries[index][:3])
				}
			default:
				currentProcessBCRGB(v.Format, mip.Width, mip.Height, input, output)
			}
		}
	}
	return NewCurrentPixelData(target)
}

func currentRGBByteChannels(v NIFPixelData) ([3]int, error) {
	out := [3]int{-1, -1, -1}
	if (v.Format == 0 && (v.BitsPerPixel != 24 || v.BytesPerPixel != 3)) ||
		(v.Format == 1 && (v.BitsPerPixel != 32 || v.BytesPerPixel != 4)) {
		return out, unsupportedCurrent("RGB24 process converter requires its reached byte-channel descriptor")
	}
	offset := 0
	for _, channel := range v.Channels {
		if channel.Bits == 0 {
			continue
		}
		if channel.Bits != 8 || !channel.Signed {
			return out, unsupportedCurrent("RGB24 process converter reached another channel precision")
		}
		if channel.Type < 3 {
			if channel.Convention != 0 || out[channel.Type] != -1 {
				return out, unsupportedCurrent("RGB24 process converter has a duplicated/nonliteral RGB channel")
			}
			out[channel.Type] = offset
		} else if (channel.Type != 3 || channel.Convention != 0) && (channel.Type != 19 || channel.Convention != 5) {
			return out, unsupportedCurrent("RGB24 process converter reached another channel kind")
		}
		offset++
	}
	if offset != int(v.BytesPerPixel) || out[0] < 0 || out[1] < 0 || out[2] < 0 {
		return out, unsupportedCurrent("RGB24 process converter has no complete ordered RGB channels")
	}
	return out, nil
}

func currentProcessBCRGB(format, width, height uint32, input, output []byte) {
	blockBytes := 8
	if format != 4 {
		blockBytes = 16
	}
	blocksX := (int(width) + 3) / 4
	endpoint := func(word uint16) [3]byte { return [3]byte{byte(word>>8) & 0xf8, byte(word>>3) & 0xfe, byte(word << 3)} }
	for by := 0; by < (int(height)+3)/4; by++ {
		for bx := 0; bx < blocksX; bx++ {
			block := input[(by*blocksX+bx)*blockBytes:]
			if format != 4 {
				block = block[8:]
			}
			c0, c1 := binary.LittleEndian.Uint16(block), binary.LittleEndian.Uint16(block[2:])
			palette := [4][3]byte{endpoint(c0), endpoint(c1)}
			for c := range 3 {
				a, b := uint16(palette[0][c]), uint16(palette[1][c])
				if format == 4 && c0 <= c1 {
					palette[2][c], palette[3][c] = byte((a+b)>>1), byte((a+b)>>1)
				} else {
					palette[2][c], palette[3][c] = byte((2*a+b)/3), byte((a+2*b)/3)
				}
			}
			codes := binary.LittleEndian.Uint32(block[4:])
			for dy := 0; dy < 4; dy++ {
				for dx := 0; dx < 4; dx++ {
					x, y := bx*4+dx, by*4+dy
					code := (codes >> uint(2*(dy*4+dx))) & 3
					if x < int(width) && y < int(height) {
						copy(output[(y*int(width)+x)*3:], palette[code][:])
					}
				}
			}
		}
	}
}
