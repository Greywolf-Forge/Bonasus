package bc

import (
	"encoding/binary"
	"errors"
	"math"
)

func DecodeBC1(w, h uint32, levels int, blocks []byte) ([]byte, error) {
	if w == 0 || h == 0 || levels < 1 {
		return nil, errors.New("invalid BC1 layout")
	}
	var pixels []byte
	for level := 0; level < levels; level++ {
		cols, rows := (uint64(w)+3)/4, (uint64(h)+3)/4
		if cols > uint64(len(blocks))/rows/8 || uint64(w) > uint64(math.MaxInt-len(pixels))/4/uint64(h) {
			return nil, errors.New("invalid BC1 source extent")
		}
		n := int(w) * int(h) * 4
		start := len(pixels)
		pixels = append(pixels, make([]byte, n)...)
		for by := range int(rows) {
			for bx := range int(cols) {
				b := blocks[:8]
				blocks = blocks[8:]
				first, second := binary.LittleEndian.Uint16(b), binary.LittleEndian.Uint16(b[2:])
				colors := [4][4]byte{rgb565(first), rgb565(second)}
				if first > second {
					for c := range 3 {
						a, z := uint32(colors[0][c]), uint32(colors[1][c])
						colors[2][c], colors[3][c] = byte((2*a+z)/3), byte((a+2*z)/3)
					}
					colors[2][3], colors[3][3] = 255, 255
				} else {
					for c := range 3 {
						colors[2][c] = byte((uint32(colors[0][c]) + uint32(colors[1][c])) / 2)
					}
					colors[2][3] = 255
				}
				selectors := binary.LittleEndian.Uint32(b[4:])
				for dy := 0; dy < 4 && by*4+dy < int(h); dy++ {
					for dx := 0; dx < 4 && bx*4+dx < int(w); dx++ {
						at := start + ((by*4+dy)*int(w)+bx*4+dx)*4
						copy(pixels[at:at+4], colors[(selectors>>(2*(dy*4+dx)))&3][:])
					}
				}
			}
		}
		if level+1 < levels && w == 1 && h == 1 {
			return nil, errors.New("excess BC1 levels")
		}
		w, h = max(1, w/2), max(1, h/2)
	}
	if len(blocks) != 0 {
		return nil, errors.New("extra BC1 blocks")
	}
	return pixels, nil
}

func rgb565(v uint16) [4]byte {
	r, g, b := byte(v>>11), byte((v>>5)&63), byte(v&31)
	return [4]byte{r<<3 | r>>2, g<<2 | g>>4, b<<3 | b>>2, 255}
}
