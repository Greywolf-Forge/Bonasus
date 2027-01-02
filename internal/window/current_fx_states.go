// SPDX-License-Identifier: MIT
package window

import (
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/window/fxprogram"
)

func currentFXPassStates(states []fxprogram.State, shape *nap.RestShape) (nap.NIFZBufferPropertyRaw, nap.NIFAlphaPropertyRaw, error) {
	z := nap.NIFZBufferPropertyRaw{Flags: 15, TestFunction: 3}
	a := nap.NIFAlphaPropertyRaw{Flags: 0xec}
	if shape.Raster.Depth != nil {
		z = *shape.Raster.Depth
	}
	if shape.Alpha != nil {
		a.Flags, a.Threshold = shape.Alpha.Flags, shape.Alpha.Threshold
	}
	compare := [...]uint16{0, 7, 1, 2, 3, 4, 5, 6, 0}
	blend := [...]uint16{0, 1, 0, 2, 3, 6, 7, 8, 9, 4, 5}
	for _, state := range states {
		v := state.Value
		switch state.Name {
		case "D3DRS_ZENABLE", "D3DRS_ZWRITEENABLE", "D3DRS_ALPHABLENDENABLE", "D3DRS_ALPHATESTENABLE":
			if v > 1 {
				break
			}
			switch state.Name {
			case "D3DRS_ZENABLE":
				z.Flags = z.Flags&^1 | uint16(v)
			case "D3DRS_ZWRITEENABLE":
				z.Flags = z.Flags&^2 | uint16(v)<<1
			case "D3DRS_ALPHABLENDENABLE":
				a.Flags = a.Flags&^1 | uint16(v)
			case "D3DRS_ALPHATESTENABLE":
				a.Flags = a.Flags&^0x200 | uint16(v)<<9
			}
			continue
		case "D3DRS_ZFUNC", "D3DRS_ALPHAFUNC":
			if v == 0 || v >= uint32(len(compare)) {
				break
			}
			if state.Name == "D3DRS_ZFUNC" {
				z.TestFunction = uint32(compare[v])
				z.Flags = z.Flags&^(7<<2) | compare[v]<<2
			} else {
				a.Flags = a.Flags&^(7<<10) | compare[v]<<10
			}
			continue
		case "D3DRS_SRCBLEND", "D3DRS_DESTBLEND":
			if v == 0 || v >= uint32(len(blend)) {
				break
			}
			shift := 1
			if state.Name == "D3DRS_DESTBLEND" {
				shift = 5
			}
			a.Flags = a.Flags&^(15<<shift) | blend[v]<<shift
			continue
		case "D3DRS_ALPHAREF":
			a.Threshold = uint8(v)
			continue
		}
		return z, a, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("effect pass render state %s=%d", state.Name, v)}
	}
	return z, a, nil
}
