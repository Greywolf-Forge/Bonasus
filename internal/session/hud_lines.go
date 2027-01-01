//go:build bts319 && linux && amd64 && cgo

package session

import (
	"strings"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
)

type hudLines struct {
	ticks, stagger int64
	lines          []hudLine
	markers        hudMarkers
}

type hudLine struct {
	text  string
	until int64
}

const hudVisibleRows = 6

func (l *hudLines) advance(owner *services, busy bool, delay int64, bullet func() (int32, error), format func(HUDMessage) (string, error)) (string, bool, error) {
	h := &owner.hud
	changed := false
	if h.clearEvents {
		changed = len(l.lines) != 0
		l.lines = nil
		h.clearEvents = false
	}
	if !busy || owner.cityScreen {
		l.ticks++
		live := l.lines[:0]
		for _, line := range l.lines {
			if line.until >= l.ticks {
				live = append(live, line)
			} else {
				changed = true
			}
		}
		clear(l.lines[len(live):])
		l.lines = live
	}
	if !busy {
		l.stagger++
		if len(h.published) == 0 && len(h.pending) > 0 && l.stagger > 4*delay {
			if err := owner.releaseHUDHead(); err != nil {
				return "", false, err
			}
		}
	}

	for _, m := range h.published {
		l.stagger = 0
		text, err := format(m)
		if err != nil {
			return "", false, err
		}

		if m.Text == "" || m.Length < 0 {
			continue
		}
		if len(l.lines) == hudVisibleRows {
			l.lines = l.lines[:hudVisibleRows-1]
		}
		l.lines = append(l.lines, hudLine{})
		copy(l.lines[1:], l.lines)
		l.lines[0] = hudLine{text, l.ticks + 4*int64(m.Length)}
		changed = true
	}
	h.published = nil
	if !changed {
		return "", false, nil
	}
	if len(l.lines) == 0 {
		return "", true, nil
	}

	glyph, err := bullet()
	if err != nil {
		return "", false, err
	}
	var b strings.Builder
	for i, line := range l.lines {
		if i != 0 {
			b.WriteByte('\n')
		}
		b.WriteRune(rune(uint16(glyph)))
		b.WriteString(line.text)
	}
	return b.String(), true, nil
}

func (h *services) publishEventMessages() {
	if h.hud.publish == nil {
		return
	}
	text := h.hud.current
	if h.cityScreen || h.catalog.NoEventMessages() {
		text = nil
	}
	h.hud.publish(text)
}

func (h *services) updateEventMessages(text string, changed bool, err error) error {
	if err != nil {
		return err
	}
	if changed {
		h.hud.current = &text
		h.publishEventMessages()
	}
	return nil
}

func AdvanceHUDLines(p gamecore.Provider, busy bool) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	l := &h.hud.rows
	var delay int32
	if !busy && len(h.hud.pending) > 0 && len(h.hud.published) == 0 {
		delay, err = getDefineInt(p, "EVENT_MESSAGE_STAGGER_TIME")
		if err != nil {
			return err
		}
	}
	return h.updateEventMessages(l.advance(h, busy, int64(delay), func() (int32, error) {

		if code := h.engineSettings.Int("MessageBullet", 0); code > 0 && code < 256 {
			text, err := h.codePage.Decode([]byte{byte(code)})
			if err != nil {
				return 0, err
			}
			for _, r := range text {
				return int32(r), nil
			}
		}
		const bulletChar = 4
		return gfc.ReadFFontSymbol(applicationFontSource{h, p}, bulletChar)
	}, func(m HUDMessage) (string, error) {
		if m.Color < 0 {
			return m.Text, nil
		}
		c, err := InfoColor(p, int32(m.Color))
		if err != nil {
			return "", err
		}
		if err := l.markers.show(p, h, m, c); err != nil {
			return "", err
		}
		return hudLineText(m.Text, c)
	}))
}

func hudLineText(text string, color [4]float32) (string, error) {
	wrapped, err := logColor(text, color)
	if err != nil {
		return "", err
	}
	if strings.Contains(text, "</color>") {
		return text, nil
	}
	return wrapped, nil
}
