package gametext

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
)

type GlyphQuad struct {
	X0, Y0, X1, Y1 float32
	U0, V0, U1, V1 float32
	Color          [4]float32
}
type GlyphRun struct {
	Quads  []GlyphQuad
	Glyphs int
}

func bitmapTag(text []uint16) (int, [4]float32, bool, error) {
	var color [4]float32
	if len(text) == 0 || text[0] != '<' {
		return 0, color, false, nil
	}
	prefix := func(s string) bool {
		if len(text) < len(s) {
			return false
		}
		for i := range len(s) {
			if uint16(s[i]) != text[i] {
				return false
			}
		}
		return true
	}
	if prefix("<REVERTCOLOR>") {
		return 13, color, true, nil
	}
	if prefix("</color>") {
		return 8, color, true, nil
	}
	if !prefix("<COLOR:") && !prefix("<color=") {
		return 0, color, false, nil
	}
	p := 7
	for i := range color {
		start := p
		n := uint32(0)
		for p < len(text) && text[p] >= '0' && text[p] <= '9' {
			n = n*10 + uint32(text[p]-'0')
			if n > 255 {
				return 0, color, false, errors.New("invalid GameFont color component")
			}
			p++
		}
		end := uint16(',')
		if i == 3 {
			end = '>'
		}
		if p == start || p >= len(text) || text[p] != end {
			return 0, color, false, errors.New("malformed GameFont color")
		}
		color[i] = float32(n) * math.Float32frombits(0x3b808081)
		p++
	}
	return p, color, false, nil
}

var ErrEmptyEntityNumber = errors.New("empty decimal character reference")

func EntityPrefix(s string) (string, int, error) {
	if len(s) > 0 && (s[0] == '#' || s[0] >= '0' && s[0] <= '9') {
		start := 0
		if s[0] == '#' {
			start++
		}
		n := start
		for n < len(s) && s[n] >= '0' && s[n] <= '9' {
			n++
		}
		end := n
		if end < len(s) && s[end] == ';' {
			end++
		}
		if n == start {
			return "", end, ErrEmptyEntityNumber
		}
		value, err := strconv.ParseInt(s[start:n], 10, 32)
		if err != nil {
			return "", 0, err
		}
		r := rune(uint16(value))
		if utf16.IsSurrogate(r) {
			return "", 0, errors.New("isolated formatted UTF-16 surrogate")
		}
		return string(r), end, nil
	}
	for _, x := range [...]struct{ name, value string }{
		{"lt", "<"}, {"gt", ">"}, {"amp", "&"}, {"quot", "\""}, {"nbsp", "\uffa0"},
	} {
		n := len(x.name)
		if len(s) < n || !strings.EqualFold(s[:n], x.name) {
			continue
		}
		if len(s) > n && s[n] == ';' {
			n++
		}
		return x.value, n, nil
	}
	n := strings.IndexAny(s, ";\x00")
	if n < 0 {
		n = len(s)
	} else if s[n] == ';' {
		n++
	}
	return "", n, nil
}

func PlainBitmapText(text string) (string, error) {
	var out strings.Builder
	for i := 0; i < len(text); {
		c := text[i]
		i++
		switch c {
		case '<':
			start := i
			at := strings.IndexByte(text[i:], '>')
			if at < 0 {
				at = len(text) - i
			}
			end := i + at
			tag := strings.TrimLeft(text[i:end], " ")
			closing := strings.HasPrefix(tag, "/")
			tag = strings.TrimPrefix(tag, "/")
			name := ""
			for _, k := range []string{"color", "font", "br", "b", "u", "img", "i", "strike", "tab", "link"} {
				if len(tag) >= len(k) && strings.EqualFold(tag[:len(k)], k) {
					name = k
					break
				}
			}
			switch {
			case name == "":
				out.WriteString(text[start:end])
			case !closing && name == "br":
				out.WriteByte('\n')
			case !closing && name == "tab":
				out.WriteByte('\t')
			case !closing && name == "img":
				k := 0
				for k < len(tag) && ((tag[k] >= 'a' && tag[k] <= 'z') || (tag[k] >= 'A' && tag[k] <= 'Z') || (tag[k] >= '0' && tag[k] <= '9')) {
					k++
				}
				if k < len(tag) && tag[k] == '=' {
					return "", errors.New("inline image needs a formatted GameFont resource")
				}
			}
			i = end
			if i < len(text) {
				i++
			}
		case '&':
			literal, n, err := EntityPrefix(text[i:])
			if err != nil {
				return "", err
			}
			out.WriteString(literal)
			i += n
		default:
			out.WriteByte(c)
		}
	}
	return out.String(), nil
}

func (f *BitmapFont) Centered(text string) (GlyphRun, error) {
	return f.positioned(text, false)
}

func (f *BitmapFont) RightAligned(text string) (GlyphRun, error) {
	return f.positioned(text, true)
}

func (f *BitmapFont) positioned(text string, right bool) (GlyphRun, error) {
	units := utf16.Encode([]rune(text))
	type letter struct {
		key   uint16
		g     Glyph
		color [4]float32
	}
	var lines [][]letter
	var widths []float32
	row := []letter(nil)
	var width float32
	white := [4]float32{1, 1, 1, 1}
	ink := white
	for i := 0; i < len(units); i++ {
		n, tag, reset, e := bitmapTag(units[i:])
		if e != nil {
			return GlyphRun{}, e
		}
		if n != 0 {
			if reset {
				ink = white
			} else {
				ink = tag
			}
			i += n
			if i == len(units) {
				break
			}
		}
		k := units[i]
		if k == '\n' {
			lines = append(lines, row)
			widths = append(widths, width)
			row = nil
			width = 0
			continue
		}
		g, ok := f.Glyphs[k]
		if !ok && f.unwritten[k] {
			return GlyphRun{}, fmt.Errorf("GameFont U+%04X has no physical cell", k)
		}
		if !ok {
			g, ok = f.Glyphs['?']
		}
		if !ok {
			return GlyphRun{}, fmt.Errorf("no GameFont fallback for U+%04X", k)
		}
		color := ink
		if !g.Tintable {
			color[0], color[1], color[2] = 1, 1, 1
		}
		row = append(row, letter{k, g, color})
		width += float32(g.Width + 1 - g.Subtract)
	}
	lines = append(lines, row)
	widths = append(widths, width)
	var run GlyphRun
	iw, ih := 1/float32(f.Atlas.Rect.Dx()), 1/float32(f.Atlas.Rect.Dy())
	y := float32(.5)
	height := float32(f.Height)
	for i, row := range lines {
		x := float32(.5) - widths[i]*.5
		if right {
			x = .5 - widths[i]
		} else if i == 0 {
			x = .5 - float32(math.Trunc(float64(widths[i])*.5))
		}
		for _, l := range row {
			g := l.g
			if l.key != ' ' {
				if run.Glyphs >= math.MaxUint16/4 {
					return GlyphRun{}, errors.New("glyph run exceeds native NiTriShapeData vertex count")
				}
				top := y - float32(g.Offset)
				u, v := float32(g.X)*iw, float32(g.Y)*ih
				q := GlyphQuad{x, top, x + float32(g.Width), top - height, u, v, u + float32(g.Width)*iw, v + height*ih, l.color}
				run.Quads = append(run.Quads, q)
				run.Glyphs++
			}
			x += float32(g.Width + 1 - g.Subtract)
		}
		y -= height
	}
	if run.Glyphs == 0 {
		run.Quads = make([]GlyphQuad, 1)
	}
	return run, nil
}
