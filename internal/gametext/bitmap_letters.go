package gametext

import (
	"fmt"
	"image"
	"image/draw"
	"math"
	"slices"
)

func (f *BitmapFont) AddLetters(alphabet Alphabet, source *BitmapFont) error {
	if len(alphabet) == 0 {
		return nil
	}
	if !f.hasLetterAtlas() || !source.hasLetterAtlas() {
		return fmt.Errorf("incomplete bitmap alphabet")
	}
	codes := make([]rune, 0, len(alphabet))
	for code, target := range alphabet {
		if code < 0 || code > 255 || target <= 255 || target > 0xffff {
			return fmt.Errorf("invalid bitmap letter pair %U -> %U", code, target)
		}
		if _, ok := f.Glyphs[uint16(target)]; !ok {
			codes = append(codes, code)
		}
	}
	if len(codes) == 0 {
		return nil
	}
	slices.Sort(codes)
	type letter struct {
		target    uint16
		old, next Glyph
	}
	letters := make([]letter, 0, len(codes))
	bounds := f.Atlas.Bounds()
	x, y := 1, bounds.Dy()+1
	scale := func(n int) int { return int(math.Round(float64(n) * float64(f.Height-1) / float64(source.Height-1))) }
	for _, code := range codes {
		src, ok := source.Glyphs[uint16(code)]
		if !ok || src.Symbol || src.Width < 1 || src.CellHeight < 1 || src.X < 0 || src.Y < 0 || src.Width > source.Atlas.Bounds().Dx()-src.X || src.CellHeight > source.Atlas.Bounds().Dy()-src.Y {
			return fmt.Errorf("invalid source bitmap cell for %U", code)
		}
		g := src
		if source != f {
			g.Width, g.CellHeight = max(1, scale(g.Width)), f.Height-1
			g.Offset, g.Subtract = scale(g.Offset), scale(g.Subtract)
			if g.Width > bounds.Dx()-2 {
				return fmt.Errorf("bitmap letter %U wider than atlas", code)
			}
			if x+g.Width >= bounds.Dx() {
				x = 1
				y += f.Height
			}
			g.X, g.Y = x, y
			x += g.Width + 1
		}
		letters = append(letters, letter{uint16(alphabet[code]), src, g})
	}
	if source != f {
		if y+f.Height > math.MaxInt/(bounds.Dx()*4) {
			return fmt.Errorf("bitmap letter strip exceeds image bounds")
		}
		dst := image.NewNRGBA(image.Rect(0, 0, bounds.Dx(), y+f.Height))
		draw.Draw(dst, bounds, f.Atlas, image.Point{}, draw.Src)
		for _, l := range letters {
			a, b := l.old, l.next
			for row := range b.CellHeight {
				sy := a.Y + (2*row+1)*a.CellHeight/(2*b.CellHeight)
				for col := range b.Width {
					sx := a.X + (2*col+1)*a.Width/(2*b.Width)
					dst.SetNRGBA(b.X+col, b.Y+row, source.Atlas.NRGBAAt(sx, sy))
				}
			}
		}
		f.Atlas = dst
	}
	for _, l := range letters {
		f.Glyphs[l.target] = l.next
	}
	return nil
}

func (f *BitmapFont) hasLetterAtlas() bool {
	if f == nil || f.Atlas == nil || f.Glyphs == nil {
		return false
	}
	b := f.Atlas.Bounds()
	return b.Min == (image.Point{}) && b.Dx() > 0 && f.Height >= 2 && f.Height <= b.Dy()
}
