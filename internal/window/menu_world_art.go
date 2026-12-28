//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

type WorldArt struct {
	Model, Climate, Decal, Gloss string
	Scale                        float32
}
type WorldPicker func(string, [3]int32) (WorldArt, error)

const (
	pickerProjectionWidth = 526
	pickerFrameHeight     = 310
	pickerFrameWidth      = 436
)

func worldPickerFrame(width, height, preferredWidth, preferredHeight int32) [4]float32 {
	w, h := float32(width), float32(height)
	scale := min(float32(preferredHeight), h) / worldPreviewHeight
	x := max(0, (w-float32(preferredWidth)*pickerFrameWidth/worldPreviewWidth)/2)
	y, half := h/2+2*scale, pickerFrameHeight*scale/2
	return [4]float32{x / w, 1 - x/w, 1 - (y-half)/h, 1 - (y+half)/h}
}

func (p *menuPreviewSurface) world(s *scene, pick WorldPicker, name string, settings [3]int32) error {
	if p.path == name && p.selection == settings {
		return nil
	}
	if !s.chooser.live() || p.image == nil || s.w.textures.catalog == nil {
		return errors.New("world preview requires a live chooser and asset catalog")
	}
	art, err := pick(name, settings)
	if err != nil {
		return err
	}
	source, err := nap.LoadMenuScene(s.w.textures.catalog, art.Model)
	if err != nil {
		return err
	}
	play, err := source.NewWorldPicker(art.Climate, art.Gloss, art.Decal, art.Scale)
	if err != nil {
		return err
	}
	next := &menuBackdrop{source: source, play: play, picker: true}
	if err = next.mount(s.w, p.image, art.Model); err != nil {
		return err
	}
	if old := s.chooser.preview; old != nil {
		old.release(s.w)
	}
	s.chooser.preview = next
	s.set(p.image, "show")
	p.path, p.selection = name, settings
	return s.err
}
