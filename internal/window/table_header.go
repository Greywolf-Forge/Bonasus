//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/caption"
	"bonasusx5/internal/gfc/theme"
)

type tableHeaderContent struct {
	style                  theme.Style
	rules                  theme.ButtonContent
	crop                   *sourceCaptionCrop
	symbol                 *headerSymbol
	shown, fontTag         string
	clip, label, imageNode nodeRef
	text, lastSize         image.Point
	layer                  *theme.PanelLayer
	imageSize              image.Point
	right                  bool
}

func (s *scene) drawTableHeader(button nodeRef, style theme.Style, heading string, right bool, name string, report *SceneReport) error {
	rules, e := style.ButtonContent()
	if e != nil {
		return fmt.Errorf("%s header content: %w", name, e)
	}
	h := &tableHeaderContent{style: style, rules: rules, right: right}
	h.clip = s.add(button, "Control")
	s.set(h.clip, "set_mouse_filter", 2)
	s.set(h.clip, "set_clip_contents", true)
	if heading != "" {
		face, _, e := style.FormButtonSize()
		if e != nil {
			return e
		}
		font, e := s.w.titleFont(face)
		if e != nil {
			return e
		}
		s.setFaceCaption(font.probe, heading, 1, style)
		h.text = image.Pt(s.integer(font.probe, "get_content_width"), s.integer(font.probe, "get_content_height"))
		if h.text.X < 0 || h.text.Y < 0 || h.text.X > math.MaxInt32 || h.text.Y > math.MaxInt32 {
			return fmt.Errorf("invalid header text extent %v", h.text)
		}
		h.label = s.titleLabel(h.clip, &font.face)
		plain := s.setFaceCaption(h.label, heading, 1, style)
		if e = h.prepareCrop(s, heading, plain, font); e != nil {
			return e
		}
		s.set(button, "set_accessibility_name", plain)
	}
	if s.err != nil {
		return s.err
	}
	label := h.label
	if label == nil {
		label = button
	}
	return s.flowButton(button, label, style, name, h)
}

func (h *tableHeaderContent) prepareCrop(s *scene, heading, plain string, font *titleFont) error {
	if strings.Contains(heading, "<img=") {
		return nil
	}
	role := -1
	if heading != plain {
		src := caption.CaptureWordSource(heading)
		if len(src.Runs) != 1 || src.Plain != plain {
			return nil
		}
		run := src.Runs[0].Style
		role = run.FontRole
		if role < 0 || len(run.Colors) != 0 {
			return nil
		}
		tag := fmt.Sprintf("<font=%d%s>", role, run.FontStyle)

		closed := strings.EqualFold(heading, tag+plain+"</font>")
		if !closed && !strings.EqualFold(heading, tag+plain) {
			return nil
		}
		if s.w.glyphForeground(plain, run.SymbolRole) != plain {
			return h.bindSymbol(&s.w.font.game, plain, run.SymbolRole)
		}
		if !closed {
			return nil
		}
		face, err := h.style.NumericFont(role, run.FontStyle)
		if err != nil {
			return err
		}
		font, err = s.w.titleFont(face)
		if err != nil {
			return err
		}
		h.fontTag = tag
	}
	if role < 0 && s.w.glyphForeground(plain, role) != plain {
		return h.bindSymbol(&s.w.font.game, plain, role)
	}
	crop, err := s.prepareCaptionCrop(h.style, plain, font)
	if err != nil {
		return err
	}

	if role >= 0 && crop.profileError != nil {
		return nil
	}
	h.crop, h.shown = crop, plain
	return nil
}

type headerSymbol struct {
	unit         uint16
	advance, dot int
	mode         caption.CropMode
}

func (h *tableHeaderContent) bindSymbol(pair *gameFontPair, text string, role int) error {
	r, n := utf8.DecodeRuneInString(text)
	if n != len(text) || r == utf8.RuneError || r > 0xffff {
		return nil
	}
	font, cutoff, _ := gameCaptionBank(role, pair.source, pair.smallTag, pair.largeTag)
	if font == nil || uint16(r) < cutoff {
		return nil
	}
	g, ok := font.Glyphs[uint16(r)]
	if !ok || !g.Symbol {
		return nil
	}
	advance := gameCaptionAdvance(g)
	if advance <= 0 || advance != h.text.X {
		return nil
	}
	mode, enabled, err := h.style.ButtonCrop()
	if err != nil || !enabled {
		return err
	}
	run := &headerSymbol{unit: uint16(r), advance: advance, mode: mode}
	if mode.Dotted {
		dot, ok := font.Glyphs['.']
		if !ok || dot.Symbol || gameCaptionAdvance(dot) <= 0 {
			return nil
		}
		run.dot = gameCaptionAdvance(dot)
	}
	h.symbol = run
	return nil
}

func (g *headerSymbol) project(available int) (caption.CharCrop, error) {
	if available < math.MinInt32 || available > math.MaxInt32 {
		return caption.CharCrop{}, fmt.Errorf("symbol crop width outside source coordinates")
	}
	advance := func(unit uint16) (float64, error) {
		switch unit {
		case g.unit:
			return float64(g.advance), nil
		case '.':
			return float64(g.dot), nil
		}
		return 0, fmt.Errorf("unbound symbol crop unit %04x", unit)
	}
	return caption.CropSingleLine([]uint16{g.unit}, int32(available), caption.CropMetrics{
		Pair: func(unit, next uint16) (float64, error) { return advance(unit) }, Single: advance,
	}, g.mode)
}

func (h *tableHeaderContent) setImage(s *scene, state string, rollover bool, report *SceneReport) error {
	layer, e := h.style.ButtonImage(state, rollover)
	if e != nil {
		return e
	}
	if layer == nil && h.layer == nil || layer != nil && h.layer != nil && *layer == *h.layer {
		return nil
	}
	if h.imageNode != nil {
		s.w.destroySceneNode(h.imageNode)
		h.imageNode = nil
	}
	h.layer, h.imageSize = layer, image.Point{}
	if layer == nil {
		return nil
	}
	tex, e := s.w.themeImage(*layer)
	if e != nil {
		return e
	}
	w, ht := int(tex.info.Width), int(tex.info.Height)
	if w%layer.Columns != 0 || ht%layer.Rows != 0 {
		return fmt.Errorf("%s has an invalid button image grid", layer.Path)
	}
	h.imageSize = image.Pt(w/layer.Columns, ht/layer.Rows)

	d := themeDraw{layer: *layer, tex: tex, region: [4]int{layer.Column * h.imageSize.X, layer.Row * h.imageSize.Y, h.imageSize.X, h.imageSize.Y}, dest: gfc.Rect{Width: int32(h.imageSize.X), Height: int32(h.imageSize.Y)}, mode: theme.BitmapFixed}
	h.imageNode, e = s.paintLayers(h.clip, []themeDraw{d}, report)
	return e
}

func (h *tableHeaderContent) refresh(s *scene, state string, rollover, down bool, size image.Point, report *SceneReport) error {
	if e := h.setImage(s, state, rollover, report); e != nil {
		return e
	}
	pending := func(reason string) {
		message := fmt.Sprintf("%s: %s", h.style.Name, reason)
		if !slices.Contains(report.PendingGraphics, message) {
			report.PendingGraphics = append(report.PendingGraphics, message)
		}
	}
	available, err := h.rules.AvailableText(size, h.imageSize)
	if err != nil {
		return err
	}
	extent := h.text
	if h.crop != nil {
		projected, measured, e := h.crop.project(s, h.text, available.X)
		if e != nil {
			return e
		}
		if projected.plain != h.shown {
			text := projected.plain
			if h.fontTag != "" {
				text = h.fontTag + text + "</font>"
			}
			s.setFaceCaption(h.label, text, 1, h.style)
			h.shown = projected.plain
		}
		extent = measured
	} else if h.symbol != nil {
		plan, e := h.symbol.project(available.X)
		if e != nil {
			return e
		}
		if plan.End != 1 || plan.Dots != 0 {
			return fmt.Errorf("invalid single symbol crop %+v", plan)
		}
		extent.X = int(plan.Width)
	} else if h.text.X > max(0, available.X) {
		pending("header rich caption requires measured multi-run crop")
	}
	clip, label, icon, e := h.rules.Place(size, extent, h.imageSize, h.right, down)
	if e != nil {
		pending(e.Error())
		s.set(h.clip, "set_visible", false)
		h.lastSize = size
		return s.err
	}
	s.set(h.clip, "set_visible", true)
	place := func(n nodeRef, r image.Rectangle) {
		if n == nil {
			return
		}
		if r.Min.X < math.MinInt32 || r.Min.X > math.MaxInt32 || r.Min.Y < math.MinInt32 || r.Min.Y > math.MaxInt32 || r.Dx() > math.MaxInt32 || r.Dy() > math.MaxInt32 {
			s.err = fmt.Errorf("header geometry outside signed coordinates: %v", r)
			return
		}
		s.place(n, gfc.Rect{X: int32(r.Min.X), Y: int32(r.Min.Y), Width: int32(r.Dx()), Height: int32(r.Dy())})
	}
	place(h.clip, clip)
	place(h.label, label.Sub(clip.Min))
	place(h.imageNode, icon.Sub(clip.Min))
	h.lastSize = size
	return s.err
}
