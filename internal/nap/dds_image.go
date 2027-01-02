package nap

import (
	"fmt"
	"io"
	"math"
	"math/bits"
)

func ReadDDS2D(r io.Reader, size int64) ([]byte, DDSHeader, error) {
	return readDDS2D(r, size, false)
}

type DDSCube struct {
	Size, Levels uint32
	FourCC       string
	Faces        [6][]byte
}

func ReadDDSCube(r io.Reader, size int64) (DDSCube, error) {
	raw, h, err := readDDSImage(r, size, ddsCube)
	if err != nil {
		return DDSCube{}, err
	}
	c := DDSCube{Size: h.Width, Levels: h.Levels(), FourCC: h.FourCC}
	data := raw[ddsHeaderBytes:]
	span := len(data) / len(c.Faces)
	for i := range c.Faces {
		c.Faces[i] = data[:span:span]
		data = data[span:]
	}
	return c, nil
}

type ddsImageKind uint8

const (
	ddsPlane ddsImageKind = iota
	ddsSourcePlane
	ddsCube
)

func readDDS2D(r io.Reader, size int64, allowSourceColor bool) ([]byte, DDSHeader, error) {
	if allowSourceColor {
		return readDDSImage(r, size, ddsSourcePlane)
	}
	return readDDSImage(r, size, ddsPlane)
}

func readDDSImage(r io.Reader, size int64, kind ddsImageKind) ([]byte, DDSHeader, error) {
	var prefix [ddsHeaderBytes]byte
	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return nil, DDSHeader{}, err
	}
	h, err := ParseDDSHeader(prefix[:])
	if err != nil {
		return nil, h, err
	}
	return readDDSBody(r, size, kind, &prefix, h)
}

func readDDSBody(r io.Reader, size int64, kind ddsImageKind, prefix *[ddsHeaderBytes]byte, h DDSHeader) ([]byte, DDSHeader, error) {
	allowSourceColor := kind == ddsSourcePlane
	if kind == ddsCube {
		const allCubeFaces = 0xfe00
		if h.Caps2 != allCubeFaces || h.Depth > 1 || h.Width != h.Height || h.FourCC == "" {
			return nil, h, fmt.Errorf("expected a complete square block-compressed DDS cubemap")
		}
	} else if h.Caps2 != 0 || h.Depth > 1 {
		return nil, h, fmt.Errorf("expected a 2D DDS")
	}
	unit, unitBytes := uint64(4), uint64(16)
	if h.FourCC != "" && h.PixelFormatFlags&4 == 0 {
		return nil, h, fmt.Errorf("DDS compression flag is missing")
	}
	switch h.FourCC {
	case "DXT1":
		unitBytes = 8
	case "DXT3", "DXT5":

	case "":
		if allowSourceColor && (h.currentSourceDDSRGB16() || h.currentSourceDDSRGB24() || h.currentSourceDDSRGB32()) {

			unit, unitBytes = 1, uint64(h.RGBBitCount/8)
		} else {
			stride := h.directColorBytes()
			if stride == 0 || h.Flags&8 != 0 && uint64(h.PitchOrLinear) != uint64(h.Width)*uint64(stride) {
				if allowSourceColor {
					return nil, h, unsupportedCurrent("CURRENT DDS direct-color layout is not qualified")
				}
				return nil, h, fmt.Errorf("unsupported DDS color layout or row pitch")
			}
			unit, unitBytes = 1, uint64(stride)
		}
	default:
		return nil, h, fmt.Errorf("unsupported DDS compression %q", h.FourCC)
	}
	sourceDirectColor := allowSourceColor && h.FourCC == "" && (h.currentSourceDDSRGB16() || h.currentSourceDDSRGB24() || h.currentSourceDDSRGB32())
	levels := h.Levels()
	if sourceDirectColor {
		levels = h.currentSourceDDSLevels()
	}
	fullLevels := uint32(bits.Len32(max(h.Width, h.Height)))
	if levels == 0 || levels > fullLevels {
		if sourceDirectColor {
			return nil, h, unsupportedCurrent("CURRENT DDS direct-color implicit or extended mip count %d is not qualified", levels)
		}
		return nil, h, fmt.Errorf("invalid DDS mip count %d for %dx%d", levels, h.Width, h.Height)
	}
	if size < ddsHeaderBytes || size > math.MaxInt {
		return nil, h, fmt.Errorf("invalid DDS source size %d", size)
	}
	remaining := uint64(size - ddsHeaderBytes)
	if kind == ddsCube {

		const faces = uint64(len(DDSCube{}.Faces))
		if remaining%faces != 0 {
			return nil, h, fmt.Errorf("unequal DDS cubemap face extents")
		}
		remaining /= faces
	}

	absent := uint64(0)
	w, height := uint64(h.Width), uint64(h.Height)
	for i := uint32(0); i < levels; i++ {
		columns, rows := (w+unit-1)/unit, (height+unit-1)/unit
		if columns > remaining/rows/unitBytes {
			if kind != ddsSourcePlane || i == 0 {
				return nil, h, fmt.Errorf("DDS level %d exceeds source", i)
			}
			absent += columns*rows*unitBytes - remaining
			remaining = 0
		} else {
			remaining -= columns * rows * unitBytes
		}
		w, height = max(1, w/2), max(1, height/2)
	}

	if kind == ddsCube && remaining != 0 {
		return nil, h, fmt.Errorf("DDS cubemap has %d extra bytes per face", remaining)
	}
	if remaining != 0 && !sourceDirectColor {
		valid := h.MipMapCount != 0 && (levels == 1 || h.Caps&0x400008 == 0x400008)
		if h.FourCC == "" {
			valid = h.Flags&0x20000 != 0 && levels > 1 && h.Caps&0x401008 == 0x401008 &&
				completeDirectMipTail(w, height, unitBytes, remaining, fullLevels-levels)
		}
		if !valid {
			return nil, h, fmt.Errorf("DDS has %d bytes beyond the declared levels", remaining)
		}
	}
	h.payloadBytes = int(size) - ddsHeaderBytes - int(remaining) + int(absent)
	if !allowSourceColor && h.FourCC == "" {

		if _, err := h.rgbaBytes(h.payloadBytes); err != nil {
			return nil, h, err
		}
	}
	if sourceDirectColor {

		if _, err := currentSourceDDSColorLayout(h, h.payloadBytes, levels, h.currentSourceDDSColorHasAlpha()); err != nil {
			return nil, h, err
		}
	}
	readSize := int(size) + int(absent)
	if sourceDirectColor {

		readSize = ddsHeaderBytes + h.payloadBytes
	}
	data := make([]byte, readSize)
	copy(data, prefix[:])
	_, err := io.ReadFull(r, data[ddsHeaderBytes:readSize-int(absent)])
	if err != nil {
		return nil, h, err
	}
	return data, h, nil
}

func completeDirectMipTail(width, height, stride, remaining uint64, count uint32) bool {
	for range count {
		if width > remaining/height/stride {
			return false
		}
		remaining -= width * height * stride
		width, height = max(1, width/2), max(1, height/2)
	}
	return remaining == 0
}

func (h DDSHeader) Levels() uint32 {
	if h.Flags&0x20000 != 0 {
		return h.MipMapCount
	}
	return 1
}

func (h DDSHeader) Blocks(file []byte) []byte {
	return file[ddsHeaderBytes : ddsHeaderBytes+h.payloadBytes]
}

func (h DDSHeader) BaseBlocks(file []byte) []byte {
	if h.FourCC == "" {
		return h.Blocks(file)[:uint64(h.Width)*uint64(h.Height)*uint64(h.directColorBytes())]
	}
	width := (uint64(h.Width) + 3) / 4
	height := (uint64(h.Height) + 3) / 4
	bytes := uint64(16)
	if h.FourCC == "DXT1" {
		bytes = 8
	}
	return h.Blocks(file)[:width*height*bytes]
}

func (h DDSHeader) CoarsestDXTColor(file []byte) ([8]byte, bool) {
	if h.Levels() <= 1 {
		return [8]byte{}, false
	}
	var stride uint64
	switch h.FourCC {
	case "DXT1":
		stride = 8
	case "DXT3", "DXT5":
		stride = 16
	default:
		return [8]byte{}, false
	}
	last := h.Levels() - 1
	cols := (uint64(max(1, h.Width>>last)) + 3) / 4
	rows := (uint64(max(1, h.Height>>last)) + 3) / 4
	payload := h.Blocks(file)
	start := uint64(len(payload)) - cols*rows*stride
	return [8]byte(payload[start+stride-8:]), true
}
