//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "diplomacy.h"
*/
import "C"

import (
	"errors"
	"sync/atomic"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

type DiplomacyScreen struct {
	RestartAfterDeal func(counterpart int) error

	ClearOffers func() error
	ToggleOffer func(from, other, item, data int) error

	UpdateAttitude func(force bool) error
	latest         atomic.Pointer[diplomacyView]
	closeRequested atomic.Bool
}
type diplomacyView struct {
	open        bool
	counterpart int
}

func (s *DiplomacyScreen) Publish(open bool, counterpart int) {
	s.latest.Store(&diplomacyView{open, counterpart})
}

func (s *DiplomacyScreen) TakeCloseRequest() bool { return s.closeRequested.Swap(false) }

func RefreshConversationHUD(p gamecore.Provider) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	for _, bit := range [...]int32{3, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 23, 24, 25, 17} {
		h.setDirty(bit, true)
	}
	return nil
}

func WithDiplomacyScreen(p gamecore.Provider, screen *DiplomacyScreen, run func() error) error {
	h, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	if screen == nil || run == nil || h.diploScreen != nil {
		return errors.New("invalid or already attached diplomacy screen")
	}
	h.diploScreen = screen
	defer func() { h.diploScreen = nil }()
	return run()
}

//export x5_diplomacy_screen
func x5_diplomacy_screen(token C.uintptr_t, op C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return -1
	}
	switch op {
	case C.X5_DIPLO_IS_OPEN:
		if h.diploScreen != nil {
			if v := h.diploScreen.latest.Load(); v != nil {
				return truth(v.open)
			}
		}
		return 0
	case C.X5_DIPLO_PARTNER:
		if h.diploScreen != nil {
			if v := h.diploScreen.latest.Load(); v != nil {
				return C.int(v.counterpart)
			}
		}
		return -1
	case C.X5_DIPLO_REQUEST_CLOSE:
		if h.diploScreen != nil {
			h.diploScreen.closeRequested.Store(true)
		}
		return 0
	default:
		h.fail(errors.New("unknown diplomacy screen request"))
		return -1
	}
}

//export x5_diplomacy_begin
func x5_diplomacy_begin(token C.uintptr_t, source unsafe.Pointer, recipient C.int) {
	h := mapOwner(token)
	if h == nil {
		return
	}
	p := activeClient.Load().provider
	var f C.x5_failure

	if source == nil || recipient == -1 {
		return
	}
	var target C.x5_diplo_player
	if C.x5_diplo_player_v1(p.Handle, p.Base, recipient, &target, &f) == 0 {
		h.fail(errors.New(C.GoString(&f.text[0])))
		return
	}
	if target.alive == 0 || target.human == 0 {
		return
	}
	if C.x5_diplomacy_enqueue_v1(p.Handle, p.Base, target.player, source, &f) == 0 {
		h.fail(errors.New(C.GoString(&f.text[0])))
	}
}

func (h *services) endMPDiplomacy(p gamecore.Provider) error {
	client := activeClient.Load()
	if client == nil || client.host != h {
		return errors.New("endMPDiplomacy outside the current session owner")
	}
	if err := Check(p); err != nil {
		return err
	}
	var present C.int
	var f C.x5_failure
	if C.x5_mp_diplomacy_present_v1(p.Handle, p.Base, &present, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if present != 0 {
		return errors.New("endMPDiplomacy: registered MP screen close receiver is unsupported")
	}
	return nil
}

//export x5_end_mp_diplomacy
func x5_end_mp_diplomacy(token C.uintptr_t) C.int {
	h := mapOwner(token)
	if h == nil {

		return -1
	}
	client := activeClient.Load()
	if client == nil || client.host != h || client.token != uintptr(token) {
		h.fail(errors.New("endMPDiplomacy outside the current session owner"))
		return -1
	}
	if err := h.endMPDiplomacy(client.provider); err != nil {
		h.fail(err)
		return 0
	}
	return 1
}

//export x5_diplomacy_attitude_v1
func x5_diplomacy_attitude_v1(token C.uintptr_t, force C.int) {
	h := mapOwner(token)
	if h == nil || h.diploScreen == nil {
		return
	}
	screen := h.diploScreen
	if screen.UpdateAttitude == nil {
		h.fail(errors.New("missing diplomacy attitude receiver"))
		return
	}
	if err := screen.UpdateAttitude(force != 0); err != nil {
		h.fail(err)
	}
}
