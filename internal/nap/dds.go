// SPDX-License-Identifier: MIT

package nap

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	ddsHeaderBytes = 128
	ddsMagic       = "DDS "
)

type DDSHeader struct {
	payloadBytes     int
	HeaderSize       uint32     `json:"header_size"`
	Flags            uint32     `json:"flags"`
	Height           uint32     `json:"height"`
	Width            uint32     `json:"width"`
	PitchOrLinear    uint32     `json:"pitch_or_linear_size"`
	Depth            uint32     `json:"depth"`
	MipMapCount      uint32     `json:"mipmap_count"`
	Reserved1        [11]uint32 `json:"reserved1"`
	PixelFormatSize  uint32     `json:"pixel_format_size"`
	PixelFormatFlags uint32     `json:"pixel_format_flags"`
	FourCC           string     `json:"fourcc,omitempty"`
	FourCCRaw        uint32     `json:"fourcc_raw"`
	RGBBitCount      uint32     `json:"rgb_bit_count"`
	RMask            uint32     `json:"r_mask"`
	GMask            uint32     `json:"g_mask"`
	BMask            uint32     `json:"b_mask"`
	AMask            uint32     `json:"a_mask"`
	Caps             uint32     `json:"caps"`
	Caps2            uint32     `json:"caps2"`
	Caps3            uint32     `json:"caps3"`
	Caps4            uint32     `json:"caps4"`
	Reserved2        uint32     `json:"reserved2"`
}

func ParseDDSHeader(prefix []byte) (DDSHeader, error) {
	if len(prefix) < ddsHeaderBytes {
		return DDSHeader{}, fmt.Errorf("dds header truncated: got %d bytes, need %d", len(prefix), ddsHeaderBytes)
	}
	if string(prefix[:4]) != ddsMagic {
		return DDSHeader{}, errors.New("invalid DDS magic")
	}

	u32 := func(offset int) uint32 {
		return binary.LittleEndian.Uint32(prefix[offset : offset+4])
	}

	header := DDSHeader{
		HeaderSize:       u32(4),
		Flags:            u32(8),
		Height:           u32(12),
		Width:            u32(16),
		PitchOrLinear:    u32(20),
		Depth:            u32(24),
		MipMapCount:      u32(28),
		PixelFormatSize:  u32(76),
		PixelFormatFlags: u32(80),
		FourCCRaw:        u32(84),
		RGBBitCount:      u32(88),
		RMask:            u32(92),
		GMask:            u32(96),
		BMask:            u32(100),
		AMask:            u32(104),
		Caps:             u32(108),
		Caps2:            u32(112),
		Caps3:            u32(116),
		Caps4:            u32(120),
		Reserved2:        u32(124),
	}
	for index := range header.Reserved1 {
		header.Reserved1[index] = u32(32 + index*4)
	}

	if header.HeaderSize != 124 {
		return DDSHeader{}, fmt.Errorf("unsupported DDS header size %d", header.HeaderSize)
	}
	if header.PixelFormatSize != 32 {
		return DDSHeader{}, fmt.Errorf("unsupported DDS pixel format size %d", header.PixelFormatSize)
	}
	if header.Width == 0 || header.Height == 0 {
		return DDSHeader{}, fmt.Errorf("invalid DDS dimensions %dx%d", header.Width, header.Height)
	}

	rawFourCC := prefix[84:88]
	if rawFourCC[0] != 0 || rawFourCC[1] != 0 || rawFourCC[2] != 0 || rawFourCC[3] != 0 {
		header.FourCC = string(rawFourCC)
	}
	if header.FourCC == "DX10" {
		return DDSHeader{}, errors.New("unsupported DDS DX10 extended header")
	}
	return header, nil
}
