//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"math"
	"path"
	"strings"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

const (
	worldPreviewWidth  = 450
	worldPreviewHeight = 320
)

type menuPreviewSurface struct {
	image, portrait nodeRef
	icon            string
	box             gfc.Rect
	selection       [3]int32
	path            string
}

func previewFrame(menu theme.MainStartTheme) (theme.Style, [4]int, error) {
	var zero [4]int
	style, err := menu.ButtonStyle("Border_Leader_Style")
	if err != nil {
		return theme.Style{}, zero, err
	}
	if style == nil {
		return theme.Style{}, zero, fmt.Errorf("missing menu preview border")
	}
	margin, err := style.BorderFrameMargin()
	if err != nil {
		return theme.Style{}, zero, err
	}
	for _, edge := range margin {
		if edge > math.MaxInt32 || edge < 0 {
			return theme.Style{}, zero, fmt.Errorf("invalid preview border margin %d", edge)
		}
	}
	return *style, margin, nil
}

func (s *scene) menuPreviewSurface(parent nodeRef, menu theme.MainStartTheme, box gfc.Rect, world bool) (menuPreviewSurface, error) {
	p := menuPreviewSurface{box: box}
	style, margin, err := previewFrame(menu)
	if err != nil {
		return p, err
	}
	if box.Width <= 0 || box.Height <= 0 {
		return p, fmt.Errorf("invalid menu preview allocation %+v", box)
	}
	var tint *[4]byte
	if world {
		tint = &[4]byte{128, 128, 128, 128}
	}
	layers, err := style.BorderFrameLayers(tint)
	if err != nil {
		return p, err
	}

	x, y := int64(box.X)-int64(margin[0]), int64(box.Y)-int64(margin[1])
	w := int64(box.Width) + int64(margin[0]) + int64(margin[2])
	h := int64(box.Height) + int64(margin[1]) + int64(margin[3])
	if x < math.MinInt32 || y < math.MinInt32 || w > math.MaxInt32 || h > math.MaxInt32 {
		return p, fmt.Errorf("preview border exceeds GFC coordinates")
	}
	frame := gfc.Rect{X: int32(x), Y: int32(y), Width: int32(w), Height: int32(h)}
	plans, why, err := s.planLayers(layers, int(frame.Width), int(frame.Height), 0)
	if err != nil {
		return p, err
	}
	if why != "" {
		return p, fmt.Errorf("menu preview border: %s", why)
	}
	p.image = s.portraitSurface(parent, box)
	s.set(p.image, "hide")
	var report SceneReport
	border, err := s.paintLayers(parent, plans, &report)
	if err != nil {
		return p, err
	}
	s.place(border, frame)
	return p, s.err
}

func (p *menuPreviewSurface) show(s *scene, art, icon, backdrop string) error {
	if art == p.path && icon == p.icon && art != "" {
		return s.err
	}
	if p.portrait != nil {
		if err := s.w.destroySceneNode(p.portrait); err != nil {
			return err
		}
		p.portrait = nil
	}
	p.icon = icon
	if strings.EqualFold(path.Ext(art), ".nif") {
		port, err := s.portraitModel(p.image, p.box, art, backdrop)
		if err != nil {
			return err
		}
		if port != nil {
			s.set(p.image, "set_texture", nodeRef(nil))
			p.path, p.portrait = art, port
			s.set(p.image, "show")
			return s.err
		}
	}
	if strings.EqualFold(path.Ext(art), ".dds") {
		if _, err := s.attachTexture(p.image, art); err != nil {
			return err
		}
		s.set(p.image, "set_stretch_mode", 0)
		s.set(p.image, "show")
	} else if icon != "" {
		if _, err := s.attachButtonArt(p.image, icon); err != nil {
			return err
		}
		s.set(p.image, "set_stretch_mode", 5)
		s.set(p.image, "show")
	} else {
		s.set(p.image, "hide")
	}
	p.path = art
	return s.err
}
