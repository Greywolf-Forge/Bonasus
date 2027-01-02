// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"io"
)

type DDSHeaderIssue struct {
	Path, FourCC                       string
	Flags, Caps, Width, Height, Levels uint32
}

func (a *CurrentAssets) SetDDSCapsRepair(report func(DDSHeaderIssue)) {
	a.ddsCapsRepair = report
}

func (a *CurrentAssets) readFileDDS(r io.Reader, size int64, key string) (NIFPixelData, error) {
	var prefix [ddsHeaderBytes]byte
	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return NIFPixelData{}, err
	}
	h, err := ParseDDSHeader(prefix[:])
	if err != nil {
		return NIFPixelData{}, err
	}

	rejected := h.Flags&0x1007 != 0x1007 || h.Caps&0x401008 == 0
	kind := ddsSourcePlane
	if rejected {
		if a.ddsCapsRepair == nil || h.Flags&0x1007 != 0x1006 || h.Caps&0x1000 == 0 ||
			h.Flags&0x20000 == 0 || h.MipMapCount == 0 || h.Caps2 != 0 || h.Depth > 1 ||
			(h.FourCC != "DXT1" && h.FourCC != "DXT3" && h.FourCC != "DXT5") {
			return NIFPixelData{}, errCurrentSourceNoPixels
		}
		kind = ddsPlane
	} else if h.Caps2&0x200 != 0 {

		if h.Caps2&0xfc00 != 0xfc00 {
			return NIFPixelData{}, errCurrentSourceNoPixels
		}
		kind = ddsCube
	}
	data, parsed, err := readDDSBody(r, size, kind, &prefix, h)
	if err != nil {
		return NIFPixelData{}, err
	}
	if rejected {

		if int64(parsed.payloadBytes)+ddsHeaderBytes != size || int64(len(data)) != size {
			return NIFPixelData{}, fmt.Errorf("incomplete or ambiguous DDS mip chain in %q", key)
		}
		parsed.Flags |= 1
		if parsed.MipMapCount > 1 {
			parsed.Caps |= 0x400008
		}
	}
	value, err := currentSourceDDSValue(parsed, data)
	if rejected && err == nil {
		a.ddsCapsRepair(DDSHeaderIssue{Path: key, FourCC: h.FourCC, Flags: h.Flags, Caps: h.Caps, Width: h.Width, Height: h.Height, Levels: h.MipMapCount})
	}
	return value, err
}
