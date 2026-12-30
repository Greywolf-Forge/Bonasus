//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "hud.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

type HUDMessage struct {
	Player, Turn, Length, Type, Color, X, Y int
	Force, Offscreen, Onscreen              bool
	Text, Sound, Icon                       string
}
type hudState struct {
	log                *TurnLog
	force              bool
	clearEvents        bool
	pending, published []HUDMessage
}

func (s *hudState) clearEventMessages() {
	s.published = nil
	s.clearEvents = true
}

//export x5_hud_target
func x5_hud_target(token C.uintptr_t, id, none, slots C.int, length C.size_t, historyOnly C.int) C.int {
	h := mapOwner(token)
	if h == nil || id == none || length == 0 && historyOnly == 0 {
		return 0
	}
	if id < 0 || id >= slots {
		h.fail(errors.New("invalid SDK message recipient"))
		return 0
	}
	return 1
}

func hudActions(local, alive, displayOnly bool) C.int {
	if !alive || displayOnly {
		return 0
	}
	if local {
		return C.X5_HUD_ARCHIVE | C.X5_HUD_SHOWN
	}
	return C.X5_HUD_ARCHIVE
}

//export x5_hud_add
func x5_hud_add(token C.uintptr_t, v *C.x5_hud_message, active, alive, display, historyOnly C.int) C.int {
	h := mapOwner(token)
	if h == nil || v == nil {
		return 0
	}
	if historyOnly != 0 {
		if alive != 0 {
			return C.X5_HUD_ARCHIVE | C.X5_HUD_SHOWN
		}
		return 0
	}
	local := int(v.recipient) == int(active)
	if local && !h.recordHUD(v) {
		return 0
	}
	return hudActions(local, alive != 0, int(v._type) == int(display))
}

//export x5_hud_show
func x5_hud_show(token C.uintptr_t, v *C.x5_hud_message) {
	h := mapOwner(token)
	if h == nil || v == nil {
		return
	}
	h.recordHUD(v)
}

func (h *services) decodeHUD(v *C.x5_hud_message) (HUDMessage, error) {
	text, err := wideText(v.text, v.count)
	if err != nil {
		return HUDMessage{}, err
	}
	sound, err := h.codePage.Decode([]byte(C.GoString(v.sound)))
	if err != nil {
		return HUDMessage{}, err
	}
	icon, err := h.codePage.Decode([]byte(C.GoString(v.icon)))
	if err != nil {
		return HUDMessage{}, err
	}
	return HUDMessage{
		Player: int(v.recipient), Turn: int(v.turn), Length: int(v.length), Type: int(v._type),
		Color: int(v.color), X: int(v.x), Y: int(v.y), Force: v.force != 0,
		Offscreen: v.offscreen != 0, Onscreen: v.onscreen != 0,
		Text: text, Sound: sound, Icon: icon,
	}, nil
}

func (h *services) recordHUD(v *C.x5_hud_message) bool {
	message, err := h.decodeHUD(v)
	if err != nil {
		h.fail(err)
		return false
	}
	if err := h.publishHUD(message); err != nil {
		h.fail(err)
		return false
	}
	return true
}

func (h *services) publishHUD(message HUDMessage) error {
	if message.Force {
		return h.presentHUD(message)
	}
	h.hud.pending = append(h.hud.pending, message)
	return nil
}

func (h *services) presentHUD(message HUDMessage) error {
	h.hud.published = append(h.hud.published, message)
	return h.playScreenSound(message.Sound)
}

func (h *services) releaseHUDHead() error {
	q := h.hud.pending
	m := q[0]
	q[0] = HUDMessage{}
	h.hud.pending = q[1:]
	if len(q) == 1 {
		h.hud.pending = nil
	}
	return h.presentHUD(m)
}

func (h *services) flushHUD() error {
	for len(h.hud.pending) > 0 {
		if err := h.releaseHUDHead(); err != nil {
			return err
		}
	}
	return nil
}

//export x5_hud_control
func x5_hud_control(token C.uintptr_t, op, flag C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	switch op {
	case C.X5_HUD_FORCE_READ:
		return truth(h.hud.force)
	case C.X5_HUD_FORCE_WRITE:
		h.hud.force = flag != 0
	case C.X5_HUD_CLEAR_POPUPS:
		if err := h.clearQueuedForms(activeClient.Load().provider); err != nil {
			h.fail(err)
		}
	case C.X5_HUD_SHOW_LOG:
		if h.hud.log != nil {
			h.hud.log.show(int(flag))
		}
	case C.X5_HUD_TOGGLE_LOG:

		if h.hud.log != nil {
			h.hud.log.toggle()
		}
	case C.X5_HUD_DIRTY_LOG:
		if h.hud.log != nil {
			h.hud.log.mark(int(flag))
		}
	case C.X5_HUD_FLUSH:
		if err := h.flushHUD(); err != nil {
			h.fail(err)
		}
	case C.X5_HUD_CLEAR_EVENTS:
		h.hud.clearEventMessages()
	}
	return 0
}

func TakeHUDMessages(p gamecore.Provider) ([]HUDMessage, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	messages := h.hud.published
	h.hud.published = nil
	return messages, nil
}

func EncodeNarrow(p gamecore.Provider, text string) (string, error) {
	if err := Check(p); err != nil {
		return "", err
	}
	return activeClient.Load().host.codePage.Encode(text)
}
