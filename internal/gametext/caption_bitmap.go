// SPDX-License-Identifier: MIT
package gametext

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"unicode/utf16"
)

func DecodeCaptionBitmapFont(src *image.NRGBA) (*BitmapFont, error) {
	return decodeCaptionBitmapFont(src, utf16.Encode([]rune(bitmapLetters)), 4)
}

const captionGlyphSlots = 0x400

func decodeCaptionBitmapFont(src *image.NRGBA, characters []uint16, spaceAdvance int) (*BitmapFont, error) {
	if src == nil || src.Rect.Min != (image.Point{}) || src.Rect.Empty() {
		return nil, errors.New("empty caption GameFont image")
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	if w > math.MaxInt/4 || src.Stride < w*4 || len(src.Pix) < w*4 ||
		h-1 > (len(src.Pix)-w*4)/src.Stride {
		return nil, errors.New("invalid caption GameFont pixel storage")
	}
	reader := captionCellReader{image: src, width: w, height: h}
	font := &BitmapFont{Glyphs: make(map[uint16]Glyph), DefaultCode: 0x1f}
	var code, maximum, firstGenerated uint16
	generated := false
	emitted := 0
	for emitted < captionGlyphSlots {
		switch {
		case emitted < len(characters):
			code = characters[emitted]
		case emitted == len(characters):
			code = maximum + 1

			firstGenerated, generated = code, true
			font.SymbolStart = code
		default:
			code++
		}
		skipped := 0
		var cell captionCell
		var found bool
		for {
			var err error
			cell, found, err = reader.next()
			if err != nil {
				return nil, err
			}
			if !found || !cell.empty {
				break
			}

			if skipped == 0 || cell.x == 0 {
				skipped++
			}
			reader.x += cell.width + 1
		}
		if !found {
			break
		}
		for range skipped {

			for {
				code++
				if code%25 == 0 {
					break
				}
			}
		}
		font.Glyphs[code] = Glyph{
			X: cell.x, Y: cell.y, Width: cell.width, CellHeight: cell.height,
			Subtract: cell.rightGreen,
		}
		maximum = max(maximum, code)
		emitted++
		reader.x += cell.width + 1
	}
	if emitted < 2 {
		return nil, errors.New("caption GameFont has fewer than two physical glyphs")
	}

	space, present := font.Glyphs[' ']
	if !present {
		space.CellHeight = 1
	}
	space.Subtract = space.Width + 1 - spaceAdvance
	font.Glyphs[' '] = space
	for cp, glyph := range font.Glyphs {
		glyph.Symbol = generated && cp >= firstGenerated

		glyph.Tintable = !glyph.Symbol && tintable(cp)
		font.Glyphs[cp] = glyph
	}
	font.Height = reader.firstHeight + 1
	font.Atlas = &image.NRGBA{Pix: slices.Clone(src.Pix), Stride: src.Stride, Rect: src.Rect}
	return font, nil
}

type captionCell struct {
	x, y, width, height int
	rightGreen          int
	empty               bool
}

type captionCellReader struct {
	image                                       *image.NRGBA
	width, height, x, y, rowHeight, firstHeight int
}

const (
	captionMagenta = 0x00ff00ff
	captionCyan    = 0x00ffff00
	captionWhite   = 0x00ffffff
)

func (r *captionCellReader) pixel(x, y int) uint32 {
	at := y*r.image.Stride + x*4
	return binary.LittleEndian.Uint32(r.image.Pix[at : at+4])
}

func (r *captionCellReader) next() (captionCell, bool, error) {
	var cell captionCell
	if r.y >= r.height {
		return cell, false, nil
	}
	if r.x < 0 || r.x >= r.width {
		return cell, false, errors.New("caption GameFont cell cursor outside atlas")
	}
	newRow := r.x == 0
	if r.pixel(r.x, r.y) == captionMagenta {
		if r.rowHeight >= r.height-r.y-1 {
			return cell, false, nil
		}
		r.y += r.rowHeight + 1
		r.x, newRow = 0, true
		if r.pixel(0, r.y) == captionMagenta {
			return cell, false, nil
		}
	}
	cell.x, cell.y = r.x, r.y
	for cell.width < r.width-r.x {
		v := r.pixel(r.x+cell.width, r.y)
		if v == captionMagenta || v == captionCyan {
			break
		}
		cell.width++
	}
	if cell.width == 0 || cell.width == r.width-r.x {
		return cell, false, fmt.Errorf("caption GameFont missing right separator at %d,%d", r.x, r.y)
	}
	for cell.height < r.height-r.y {
		v := r.pixel(r.x, r.y+cell.height)
		if v == captionMagenta || v == captionCyan {
			break
		}
		cell.height++
	}
	if cell.height == 0 || cell.height == r.height-r.y {
		return cell, false, fmt.Errorf("caption GameFont missing bottom separator at %d,%d", r.x, r.y)
	}
	if newRow {
		r.rowHeight = cell.height
		if r.firstHeight == 0 {
			r.firstHeight = cell.height
		}
	}
	cell.empty = true
	for dy := 0; dy < cell.height; dy++ {
		for dx := 0; dx < cell.width; dx++ {
			if r.pixel(r.x+dx, r.y+dy) != captionWhite {
				cell.empty = false
			}
		}
	}
	if !cell.empty {

		for dy := 0; dy < cell.height; dy++ {
			green := int(r.pixel(r.x+cell.width, r.y+dy) >> 8 & 255)
			if green > 0 && green < 128 {
				cell.rightGreen = green
			}
		}
	}
	return cell, true, nil
}
