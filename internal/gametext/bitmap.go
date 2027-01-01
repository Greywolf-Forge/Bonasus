package gametext

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"slices"
)

type FontGroup struct {
	Units []uint16
	Rows  int
}
type Glyph struct {
	X, Y, Width, CellHeight, Offset, Subtract int
	Tintable, Symbol                          bool
}

type BitmapBank struct {
	Font *BitmapFont
	SHA  string
}
type CaptionBanks struct {
	Small, Large *BitmapBank
}
type BitmapFont struct {
	Height    int
	Glyphs    map[uint16]Glyph
	Atlas     *image.NRGBA
	unwritten map[uint16]bool

	SymbolStart uint16
	DefaultCode uint16
}

func tintable(c uint16) bool {

	table := [32]byte{0, 0, 0, 0, 255, 255, 255, 255, 255, 255, 255, 255, 255, 255, 255, 127, 253, 95, 254, 223, 254, 255, 255, 255, 255, 255, 255, 255, 255, 255, 255, 255}
	if c >= 256 {
		table = [32]byte{0, 2, 0, 0, 255, 255, 255, 255, 255, 255, 255, 255, 255, 255, 255, 127, 0, 0, 0, 0, 255, 255, 255, 255, 255, 255, 255, 255, 255, 255, 255, 255}
	}
	low := uint8(c)
	return table[low>>3]&(1<<(low&7)) != 0
}

func DecodeBitmapFont(src *image.NRGBA, groups []FontGroup) (*BitmapFont, error) {
	if src == nil || src.Bounds().Min != (image.Point{}) || src.Bounds().Empty() {
		return nil, errors.New("empty GameFont image")
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	characters, excludedUnits, err := FFontCharacters(groups)
	if err != nil {
		return nil, err
	}
	excluded := make(map[uint16]bool, len(excludedUnits))
	for _, unit := range excludedUnits {
		excluded[unit] = true
	}
	pixels := func(x, y int) uint32 {
		off := y*src.Stride + 4*x
		return binary.LittleEndian.Uint32(src.Pix[off : off+4])
	}
	sep := func(y int) bool {
		for x := 0; x < w; x++ {
			if pixels(x, y) != 0x00ff00ff {
				return false
			}
		}
		return true
	}
	nextY := func(start int) (int, bool) {
		for y := start; y < h; y++ {
			if sep(y) {
				return y + 1, y+1 < h && !sep(y+1)
			}
		}
		return 0, false
	}
	height, ok := nextY(0)
	if !ok || height <= 0 {
		return nil, errors.New("GameFont has no first separator row")
	}
	raw := make([]Glyph, len(characters)+1)
	valid := make([]bool, len(raw))
	index := make(map[uint16]int)
	for i, u := range characters {
		index[u] = i
	}
	index[' '] = len(characters)
	x, y := 0, 0
	rowEnd := height - 1
	column := func(x, y int, subtract *int) (bool, int) {
		vertical := 0
		for r := y; r < rowEnd; r++ {
			v := pixels(x, r)
			green := int(v >> 8 & 255)
			advance := v&0x00ff00ff == 0x00ff00ff && green > 0 && green < 128
			if advance {
				*subtract = green
			}
			if v == 0x00ffff00 {
				if r < y+height {
					vertical = y - r - 2 + height
				}
			} else if !advance && v != 0x00ff00ff {
				return false, 0
			}
		}
		return true, vertical
	}
	for _, unit := range characters {
		if y+height > h {
			return nil, errors.New("GameFont row exceeds bitmap")
		}
		g := Glyph{X: x, Y: y, CellHeight: rowEnd - y, Tintable: tintable(unit) && !excluded[unit], Symbol: excluded[unit]}
		var ready bool
		for x < w {
			ready, g.Offset = column(x, y, &g.Subtract)
			if ready {
				break
			}
			g.Width++
			x++
		}
		if !ready || rowEnd <= y {
			return nil, fmt.Errorf("GameFont U+%04X lost separator at %d,%d", unit, x, y)
		}
		raw[index[unit]] = g
		valid[index[unit]] = true
		x++
		if x < w {
			s, _ := column(x, y, &g.Subtract)
			if !s {
				continue
			}
		}
		x = 0
		next, ok := nextY(y)
		if !ok || next-y == 1 {
			break
		}
		y = next
		end, _ := nextY(y)
		rowEnd = end - 1
	}
	if !valid[0] {
		return nil, errors.New("missing first GameFont glyph")
	}
	space := index[' ']
	raw[space].X, raw[space].Width, raw[space].Subtract = 0, raw[0].Width/2+1, 0
	valid[space] = true
	f := &BitmapFont{Height: height, Glyphs: make(map[uint16]Glyph, len(index)), Atlas: &image.NRGBA{Pix: slices.Clone(src.Pix), Stride: src.Stride, Rect: src.Rect}}
	for unit, i := range index {
		if !valid[i] {
			if !excluded[unit] {
				return nil, fmt.Errorf("GameFont U+%04X has no physical cell", unit)
			}
			if f.unwritten == nil {
				f.unwritten = make(map[uint16]bool)
			}
			f.unwritten[unit] = true
			continue
		}
		f.Glyphs[unit] = raw[i]
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := pixels(x, y)
			if v == 0x00ff00ff || v == 0x00ffff00 {
				at := y*f.Atlas.Stride + x*4
				f.Atlas.Pix[at], f.Atlas.Pix[at+1], f.Atlas.Pix[at+2] = 255, 255, 255
			}
		}
	}
	return f, nil
}
