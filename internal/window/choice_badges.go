//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT

package window

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"

	"bonasusx5/internal/gfc"
)

type BadgeKind uint8

const (
	BadgeReady BadgeKind = iota + 1
	BadgeDownload
	BadgeUnavailable
	BadgeBusy
	BadgeRetry
)
const badgeWidth = 26

type ChoiceBadge struct {
	Kind    BadgeKind
	Detail  string
	Actions [2]string
}

type ChoiceBadges struct {
	Read    func() []ChoiceBadge
	Confirm func(int) bool
	Action  func(row, button int) bool
}

type mountedBadge struct {
	button, image nodeRef
	last          ChoiceBadge
}

func (s *scene) mountChoiceBadges(radio *menuRadioTable, buttons []nodeRef, listen func(nodeRef, string, func()), actions *ChoiceBadges, detail func(int, string), showActions func([]ChoiceBadge)) func() {
	mounted := make([]mountedBadge, len(buttons))
	for i, parent := range buttons {
		b := &mounted[i]

		b.image = s.add(parent, "TextureRect")
		s.set(b.image, "set_mouse_filter", 2)
		s.set(b.image, "set_expand_mode", 1)
		s.set(b.image, "set_stretch_mode", 3)
		s.set(b.image, "set_anchors_and_offsets_preset", 15)
		s.set(b.image, "set_anchor", 0, 1.0)
		s.set(b.image, "set_offset", 0, -float64(badgeWidth))
		s.set(b.image, "set_offset", 2, 0.0)
		n := s.add(b.image, "Button")
		b.button = n
		s.set(n, "set_flat", true)
		s.set(n, "set_focus_mode", 0)
		s.set(n, "set_anchors_and_offsets_preset", 15)
		s.set(n, "set_default_cursor_shape", 2)
		listen(n, "pressed", func() {
			if s.err != nil || !b.last.actionable() {
				return
			}
			if s.err = radio.group.SetValue(int32(i + 1)); s.err != nil || radio.table.retired || radio.table.released {
				return
			}
			if s.err = radio.presentSelection(i, false); s.err == nil {
				actions.Confirm(i)
			}
		})
	}
	return func() {
		rows := actions.Read()
		if len(rows) != len(mounted) {
			s.err = errors.New("mismatched choice badge count")
			return
		}
		for i, row := range rows {
			b := &mounted[i]
			if row == b.last {
				continue
			}
			if row.Kind != b.last.Kind {
				if s.err = s.badgeImage(b.image, row.Kind); s.err != nil {
					return
				}
				s.set(b.button, "set_visible", row.actionable())
			}
			s.set(b.image, "set_accessibility_name", row.Detail)
			if row.actionable() {
				s.set(b.button, "set_tooltip_text", row.Detail)
				s.set(b.button, "set_accessibility_name", row.Detail)
			}
			detail(i, row.Detail)
			b.last = row
			if s.err != nil {
				return
			}
		}
		if showActions != nil {
			showActions(rows)
		}
	}
}

func (s *scene) badgeActions(body selectorBody, listen func(nodeRef, string, func()), actions *ChoiceBadges, selected *int, done *bool) func([]ChoiceBadge) {
	if actions.Action == nil {
		return nil
	}
	var buttons, labels [2]nodeRef
	for j := range buttons {
		b := s.add(body.details, "Button")
		buttons[j] = b
		s.set(b, "set_flat", true)
		s.set(b, "set_focus_mode", 0)
		s.set(b, "set_visible", false)
		s.set(b, "set_default_cursor_shape", 2)
		labels[j] = s.titleLabel(b, &body.detailFont.face)
		s.set(labels[j], "add_theme_color_override", "default_color", rgba{1, .84, .42, 1})
		listen(b, "pressed", func() {
			if !*done && *selected >= 0 && actions.Action(*selected, j) {
				*done = true
			}
		})
	}
	var last [2]string
	return func(rows []ChoiceBadge) {
		var names [2]string
		if *selected >= 0 && *selected < len(rows) {
			names = rows[*selected].Actions
		}
		if last == names {
			return
		}
		last = names
		area := body.detailArea
		for j := len(buttons) - 1; j >= 0; j-- {
			b, label, name := buttons[j], labels[j], names[j]
			s.set(b, "set_visible", name != "")
			if name == "" {
				continue
			}
			s.set(b, "set_accessibility_name", name)
			s.place(label, gfc.Rect{Width: area.Width, Height: area.Height})
			s.setFaceCaption(label, name, 1, body.labelStyle)
			width := int32(s.integer(label, "get_content_width"))
			if width <= 0 || width+12 >= area.Width {
				s.err = fmt.Errorf("selector action %q does not fit %v", name, area)
				return
			}
			s.place(b, gfc.Rect{X: area.X + area.Width - width - 6, Y: area.Y - 3, Width: width + 8, Height: area.Height + 6})
			s.place(label, gfc.Rect{X: 4, Y: 3, Width: width, Height: area.Height})
			area.Width -= width + 16
		}
		s.place(body.detailLabel, area)
	}
}

func (b ChoiceBadge) actionable() bool {
	return b.Kind == BadgeDownload || b.Kind == BadgeRetry
}

func (s *scene) badgeImage(node nodeRef, kind BadgeKind) error {
	path := fmt.Sprintf("bonasus://badge/%d", kind)
	key := "canvas:" + path
	if _, ok := s.w.textures.byPath[key]; !ok {
		pixels := badgePixels(kind)
		if pixels == nil {
			return errors.New("unknown menu badge")
		}
		if _, err := s.w.bitmapTexture(key, []*image.NRGBA{pixels}); err != nil {
			return err
		}
	}
	_, err := s.attachTexture(node, path)
	return err
}

func badgePixels(kind BadgeKind) *image.NRGBA {
	type line [4]float64
	var strokes []line
	var ink color.NRGBA
	switch kind {
	case BadgeReady:
		ink = color.NRGBA{115, 240, 98, 255}
		strokes = []line{{3, 9, 7, 13}, {7, 13, 15, 4}}
	case BadgeUnavailable:
		ink = color.NRGBA{255, 101, 83, 255}
		strokes = []line{{4, 4, 14, 14}, {4, 14, 14, 4}}
	case BadgeDownload:
		ink = color.NRGBA{99, 212, 255, 255}
		strokes = []line{{9, 2, 9, 11}, {5, 7, 9, 11}, {13, 7, 9, 11}, {3, 14, 3, 15}, {3, 15, 15, 15}, {15, 15, 15, 14}}
	case BadgeBusy:
		ink = color.NRGBA{210, 220, 236, 255}
		strokes = []line{{4, 9, 4, 9}, {9, 9, 9, 9}, {14, 9, 14, 9}}
	case BadgeRetry:
		ink = color.NRGBA{255, 207, 90, 255}
		strokes = []line{{5, 5, 7, 3}, {7, 3, 11, 3}, {11, 3, 13, 5}, {13, 5, 13, 7}, {13, 7, 9, 10}, {9, 10, 9, 11}, {9, 15, 9, 15}}
	default:
		return nil
	}
	out := image.NewNRGBA(image.Rect(0, 0, 18, 18))
	for y := 0; y < 18; y++ {
		for x := 0; x < 18; x++ {
			near := math.Inf(1)
			for _, l := range strokes {
				dx, dy := l[2]-l[0], l[3]-l[1]
				rx, ry := float64(x)+0.5-l[0], float64(y)+0.5-l[1]
				t := min(1.0, max(0.0, (rx*dx+ry*dy)/max(1.0, dx*dx+dy*dy)))
				near = min(near, math.Hypot(rx-t*dx, ry-t*dy))
			}
			amount := min(1.0, max(0.0, 1.9-near))
			out.SetNRGBA(x, y, color.NRGBA{uint8(float64(ink.R) * amount), uint8(float64(ink.G) * amount), uint8(float64(ink.B) * amount), uint8(230 * min(1.0, max(0.0, 2.7-near)))})
		}
	}
	return out
}
