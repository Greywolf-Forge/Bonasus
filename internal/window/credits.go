//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/presentation"
	"errors"
	"image"
	"time"
)

type CreditsPage struct {
	Source      []byte
	Font        *gametext.BitmapBank
	LastPicture string
	Slides      *presentation.RandomSlides
	Retired     <-chan struct{}
	Resume      func(<-chan struct{}) (<-chan struct{}, error)
}

func (s *scene) credits(root nodeRef, page ChoicePage, actor *canvasActor) (func(), error) {
	c := page.Credits
	if page.MainStart == nil || c.Font == nil || c.Slides == nil || c.LastPicture == "" || (c.Retired != nil && c.Resume == nil) {
		return nil, errors.New("incomplete Credits page")
	}
	lines, end, e := presentation.CreditsLayout(c.Source, c.Font.Font)
	if e != nil {
		return nil, e
	}
	style, e := page.MainStart.theme.MapSelectorPanel()
	if e != nil {
		return nil, e
	}

	frame := s.add(root, "Control")
	s.set(frame, "set_mouse_filter", 2)
	s.place(frame, gfc.Rect{Width: 1024, Height: 768})
	if _, e = s.selectorPanel(frame, *style, gfc.Rect{X: 235, Y: 40, Width: 725, Height: 640}); e != nil {
		return nil, e
	}
	picture := func(parent nodeRef, r gfc.Rect) nodeRef {
		n := s.add(parent, "TextureRect")
		s.set(n, "set_expand_mode", 1)
		s.set(n, "set_stretch_mode", 0)
		s.set(n, "set_mouse_filter", 2)
		s.place(n, r)
		return n
	}
	var photos [2]nodeRef
	for i := range photos {
		photos[i] = picture(frame, gfc.Rect{X: 80, Y: 95 + 285*int32(i), Width: 320, Height: 240})
	}
	clip := s.add(frame, "Control")
	s.set(clip, "set_mouse_filter", 2)
	s.set(clip, "set_clip_contents", true)
	s.place(clip, gfc.Rect{X: 412, Y: 45, Width: presentation.RollWidth, Height: presentation.RollHeight})
	roll := s.add(clip, "Control")
	s.set(roll, "set_mouse_filter", 2)
	actor.node = roll
	final := picture(roll, gfc.Rect{X: (presentation.RollWidth - 400) / 2, Width: 400, Height: 300})
	s.set(final, "set_position", vec2{(presentation.RollWidth - 400) / 2, end})
	if _, e = s.attachTexture(final, c.LastPicture); e != nil {
		return nil, e
	}
	font, e := s.w.bitmapTexture("city-ffont:"+c.Font.SHA, []*image.NRGBA{c.Font.Font.Atlas})
	if e != nil {
		return nil, e
	}
	var batch glyphBatch
	for _, line := range lines {
		batch.add(line.Run, presentation.RollWidth/2, -line.Y, line.Scale)
	}
	if e = s.w.canvasBatch(actor, font, batch.vertices, batch.colors, batch.indices, 0, true); e != nil {
		return nil, e
	}
	clock := c.Slides.Start()
	var paths [2]string
	retired := c.Retired
	last := time.Now()
	return func() {
		bounds := s.observedRect(root)
		s.set(frame, "set_position", vec2{float32((int32(bounds[2]) - 1024) / 2), float32((int32(bounds[3]) - 768) / 2)})
		now := time.Now()
		if err := clock.Advance(float32(now.Sub(last).Seconds())); err != nil {
			s.err = err
			return
		}
		last = now
		for i, v := range clock.Slides {
			if v.Path != paths[i] {
				if _, e := s.attachTexture(photos[i], v.Path); e != nil {
					s.err = e
					return
				}
				paths[i] = v.Path
			}
			s.set(photos[i], "set_modulate", rgba{1, 1, 1, v.Alpha})
		}
		s.set(roll, "set_position", vec2{0, -clock.Offset})
		if s.err == nil {
			select {
			case <-retired:
				retired, s.err = c.Resume(retired)
			default:
			}
		}
	}, s.err
}
