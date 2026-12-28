package presentation

import (
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/graphicscrt"
	"bytes"
	"errors"
	"math"
)

type RandomSlides struct {
	stream *graphicscrt.Stream
	order  []string
	next   int
}

func NewRandomSlides(paths []string, stream *graphicscrt.Stream) (*RandomSlides, error) {
	if len(paths) == 0 || stream == nil {
		return nil, errors.New("missing SDK random slides or graphics stream")
	}
	order := append([]string(nil), paths...)
	for _, path := range order {
		if path == "" {
			return nil, errors.New("empty SDK random slide")
		}
	}
	return &RandomSlides{order: order, stream: stream}, nil
}

func (d *RandomSlides) take() (string, error) {
	if d.stream != nil {
		cursor, ok := d.stream.Begin()
		if !ok {
			return "", errors.New("Credits graphics stream unavailable at first slide")
		}
		permutation := append([]string(nil), d.order...)
		for i := range permutation {
			j := int(cursor.Draw()) % len(permutation)
			permutation[i], permutation[j] = permutation[j], permutation[i]
		}
		if !cursor.Commit() {
			return "", errors.New("Credits graphics stream changed during shuffle")
		}
		d.order, d.stream = permutation, nil
	}
	path := d.order[d.next]
	d.next = (d.next + 1) % len(d.order)
	return path, nil
}

type SlideViewer struct {
	Path               string
	Alpha              float32
	elapsed, remaining float32
	phase              uint8
	index              int
}
type CreditsClock struct {
	Slides  [2]SlideViewer
	Offset  float32
	elapsed float32
	deck    *RandomSlides
}

const slideInterval float32 = 6.6

func (d *RandomSlides) Start() CreditsClock {
	c := CreditsClock{deck: d}
	c.Slides[1].elapsed = -slideInterval
	return c
}

func (v *SlideViewer) advance(d *RandomSlides, dt float32) error {
	elapsed := v.elapsed + dt
	if elapsed >= float32(2*v.index)*slideInterval {
		path, e := d.take()
		if e != nil {
			return e
		}
		v.Path = path
		v.index++
		v.phase, v.remaining, dt = 1, .8, 0
	}
	v.elapsed = elapsed
	v.remaining = max(0, v.remaining-dt)
	switch v.phase {
	case 1:
		v.Alpha = 1 - v.remaining
		if v.remaining == 0 {
			v.phase, v.remaining = 2, 5
		}
	case 2:
		if v.remaining == 0 {
			v.phase, v.remaining = 3, .6
		}
	case 3:
		v.Alpha = v.remaining / .6
		if v.remaining == 0 {
			v.phase = 0
		}
	}
	return nil
}

const RollWidth, RollHeight = 500, 630

var rollScale = float32(RollHeight / (800 * math.Sin(math.Atan(float64(RollHeight)/RollWidth)) * math.Tan(math.Pi/8)))

func (c *CreditsClock) Advance(dt float32) error {
	for i := range c.Slides {
		if e := c.Slides[i].advance(c.deck, dt); e != nil {
			return e
		}
	}
	c.elapsed += dt
	c.Offset = 16 * c.elapsed * rollScale
	return nil
}

type CreditLine struct {
	Y, Scale float32
	Run      gametext.GlyphRun
}

func creditText(raw []byte) (string, float32) {
	k := float32(.45)
	if len(raw) > 0 {
		switch raw[len(raw)-1] {
		case '@':
			k = .55
		case '#':
			k = .65
		case '$':
			k = .30
		}
		if k != .45 {
			raw = raw[:len(raw)-1]
		}
	}

	r := make([]rune, len(raw))
	for i, b := range raw {
		r[i] = rune(b)
	}
	return string(r), k
}

func CreditsLayout(src []byte, font *gametext.BitmapFont) ([]CreditLine, float32, error) {
	if len(src) == 0 || font == nil || font.Height <= 0 {
		return nil, 0, errors.New("missing credits text or bitmap font")
	}
	height := float32(font.Height)
	cursor := float32(RollHeight)/rollScale/2 + 2*.6*height
	var lines []CreditLine
	for _, row := range bytes.Split(src, []byte{'|'}) {
		text, k := creditText(row)
		if text != "" {
			run, e := font.Centered(text)
			if e != nil {
				return nil, 0, e
			}
			lines = append(lines, CreditLine{RollHeight/2 + cursor*rollScale, k * rollScale, run})
		}
		cursor += height * k
	}
	return lines, RollHeight/2 + cursor*rollScale, nil
}
