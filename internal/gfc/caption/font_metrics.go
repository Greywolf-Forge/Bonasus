package caption

import (
	"encoding/binary"
	"fmt"

	"bonasusx5/internal/sfnt"
)

type FontMetrics struct {
	MaxWidth, Ascent, Descent int32
}

func (m FontMetrics) Height() int32 { return m.Ascent + m.Descent }

func FontDeviceMetrics(data []byte, index, pixels int) (FontMetrics, error) {
	return deviceFontMetrics(data, index, pixels, nil)
}

type AlphaDevice struct {
	Enabled     bool
	Monochrome  bool
	First, Last int
}

func DeviceAlphaMetrics(data []byte, index, pixels int) (m FontMetrics, device AlphaDevice, err error) {
	m, err = deviceFontMetrics(data, index, pixels, &device)
	return
}

func deviceFontMetrics(data []byte, index, pixels int, device *AlphaDevice) (FontMetrics, error) {
	var m FontMetrics
	if index < 0 || pixels <= 0 || pixels > 65535 {
		return m, fmt.Errorf("invalid font face or pixels per em")
	}
	u16 := binary.BigEndian.Uint16
	tables, version, err := sfnt.Tables(data, index, "head", "hhea", "OS/2", "VDMX", "gasp")
	if err != nil {
		return m, err
	}
	head, os2, hhea := tables["head"], tables["OS/2"], tables["hhea"]
	if len(head) < 54 || len(os2) < 78 || len(hhea) < 10 {
		return m, fmt.Errorf("incomplete SFNT metrics")
	}
	if device != nil && version == "\x00\x01\x00\x00" {
		first, last := int(u16(os2[64:66])), int(u16(os2[66:68]))

		brk := first
		if first <= 1 {
			brk = first + 2
		} else if first > 255 {
			brk = 0x20
		}
		device.First, device.Last = (brk-2)&255, min(255, last)
		device.Enabled = device.First <= device.Last
		if g, ok := tables["gasp"]; ok {
			if len(g) < 4 || int(u16(g[2:])) > (len(g)-4)/4 {
				return m, fmt.Errorf("truncated GFont gasp ranges")
			}
			for i := 0; i < int(u16(g[2:])); i++ {
				row := g[4+i*4:]
				if pixels <= int(u16(row)) {
					device.Monochrome = u16(row[2:])&2 == 0
					break
				}
			}
		}
	}
	units := int64(u16(head[18:20]))
	if units == 0 {
		return m, fmt.Errorf("zero SFNT units per em")
	}
	scale := (int64(pixels)*65536 + units/2) / units
	metric := func(value int32) int32 {
		product := int64(value) * scale
		if product < 0 {
			return -int32((-product + 32768) >> 16)
		}
		return int32((product + 32768) >> 16)
	}
	signed := func(b []byte) int32 { return int32(int16(u16(b))) }
	m.MaxWidth = metric(signed(head[40:42]) - signed(head[36:38]))
	m.Ascent = int32(u16(os2[74:76]))
	m.Descent = signed(os2[76:78])
	if m.Descent < 0 {
		m.Descent = -m.Descent
	}
	if m.Ascent+m.Descent == 0 {
		m.Ascent = signed(hhea[4:6])
		m.Descent = -signed(hhea[6:8])
	}
	m.Ascent, m.Descent = metric(m.Ascent), metric(m.Descent)
	if v, ok := tables["VDMX"]; ok {
		a, d, found, e := deviceHeights(v, uint16(pixels))
		if e != nil {
			return FontMetrics{}, e
		}
		if found && a != 0 {
			m.Ascent, m.Descent = a, d
		}
	}
	if m.MaxWidth < 0 || m.Ascent < 0 || m.Descent < 0 || m.Height() <= 0 {
		return FontMetrics{}, fmt.Errorf("invalid scaled SFNT metrics %+v", m)
	}
	return m, nil
}

func deviceHeights(v []byte, ppem uint16) (ascent, descent int32, found bool, err error) {
	u16 := binary.BigEndian.Uint16
	if len(v) < 6 {
		return 0, 0, false, fmt.Errorf("truncated VDMX header")
	}
	n := int(u16(v[4:6]))
	if n > (len(v)-6)/6 {
		return 0, 0, false, fmt.Errorf("truncated VDMX ratios")
	}
	for i := 0; i < n; i++ {
		r := v[6+i*4:][:4]
		if r[0] == 0 || !((r[1] == 0 && r[2] == 0 && r[3] == 0) || r[1] == 1 && r[2] <= 1 && r[3] >= 1) {
			continue
		}
		at := int(u16(v[6+4*n+2*i:]))
		if at+4 > len(v) {
			return 0, 0, false, fmt.Errorf("truncated VDMX group")
		}
		group := v[at:]
		entries := int(u16(group[:2]))
		if entries > (len(group)-4)/6 {
			return 0, 0, false, fmt.Errorf("truncated VDMX heights")
		}
		if ppem < uint16(group[2]) || ppem > uint16(group[3]) {
			break
		}
		for j := 0; j < entries; j++ {
			row := group[4+6*j:][:6]
			h := u16(row[:2])
			if h > ppem {
				break
			}
			if h == ppem {
				return int32(int16(u16(row[2:4]))), -int32(int16(u16(row[4:6]))), true, nil
			}
		}
		break
	}
	return 0, 0, false, nil
}
