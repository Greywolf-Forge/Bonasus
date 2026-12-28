//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
)

type signPopup struct {
	world       MapSignRef
	x, y, owner int32
	live        bool
}

func (s *signPopup) reply(h *services, event gfc.FormInput) error {
	if !s.live {
		return gfc.ErrRetiredScreenInput
	}
	if err := h.signs.requireWorld(s.world); err != nil {
		return err
	}
	for group := range event.Edits {
		if group != 0 {
			return gfc.ErrRetiredScreenInput
		}
	}
	text := event.Edits[0]

	if !utf8.ValidString(text) || gfc.EditUnits(text) > 256 {
		return gfc.ErrRetiredScreenInput
	}

	if at := strings.IndexByte(text, 0); at >= 0 {
		text = text[:at]
	}
	if text == "" {
		return nil
	}

	h.enqueueSign(MapSignValue{X: s.x, Y: s.y, Owner: s.owner, Caption: utf16.Encode([]rune(text))}, false)
	return nil
}

func (h *services) makeSignPopup(x, y, owner int32, header string, ok gfc.PopupButton) *sdkForm {
	caller := &signPopup{world: h.signs.world, x: x, y: y, owner: owner, live: true}
	f := &sdkForm{sign: caller, view: gfc.PopupForm{
		Serial: h.nextForm + 1, State: 1, Header: header, HeaderAlign: 4, SDKBuilt: true,
		Content: []gfc.PopupElement{{Kind: "Edit", Group: 0, PreferredChars: 32, MaxChars: 256}},
	}}
	f.view.AddButton(ok)
	f.reply = func(_ int32, event gfc.FormInput) error { return caller.reply(h, event) }
	f.release = func() { caller.live = false }
	return f
}

func OpenMapLandmarkPopup(p gamecore.Provider, x, y int32) error {
	h, err := mapSignOwner(p)
	if err != nil {
		return err
	}
	x, y, err = canonicalSignPlot(p, x, y)
	if err != nil {
		return err
	}
	blocked, err := h.landmarkBlocked(p, x, y)
	if err != nil || blocked {
		return err
	}
	return h.openSignPopup(p, x, y, -1)
}

func (h *services) openSignPopup(p gamecore.Provider, x, y, owner int32) error {
	if h.nextForm == ^uint64(0) {
		return errors.New("Sign popup serial exhausted")
	}
	header, err := h.translations.Plain("TXT_KEY_SIGN_ENTER_CAPTION")
	if err != nil {
		return err
	}
	ok, err := h.defaultOK()
	if err != nil {
		return err
	}
	return h.launchAppForm(p, h.makeSignPopup(x, y, owner, header, ok))
}
