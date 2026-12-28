//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "hud_queries.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/platform"
	"errors"
	"fmt"
)

func BindScoreVisibility(p gamecore.Provider, visible bool) error {
	if err := Check(p); err != nil {
		return err
	}
	activeClient.Load().host.score.hidden = !visible
	return nil
}

func (h *services) toggleScoreVisibility() error {
	visible := h.score.hidden
	if p := h.mapProfile; p != nil {
		if err := displayPublication(p.SetDisplayFlag(&p.Scores, visible)); err != nil {
			return err
		}
	}
	h.score.hidden = !visible
	h.setDirty(14, true)
	return nil
}
func (h *services) toggleScoreMinimized() {
	h.score.minimized = !h.score.minimized
	h.setDirty(14, true)
}

func contactStorageWords(last int32) int {
	return int((uint32(last)*4 + 4) / 4)
}

func (h *services) constructContacts(p gamecore.Provider) error {
	if h == nil || h.tid != platform.ThreadID() || p.Handle == nil || p.Base == nil ||
		h.group == nil || h.selectionProvider != p || activeClient.Load() != nil ||
		h.opened || h.closed {
		return errors.New("contact constructor outside its cold SDK owner")
	}
	if h.score.stamps != nil {
		return errors.New("interface contacts already constructed")
	}
	if h.err != nil {
		return h.err
	}
	var last C.int32_t
	var f C.x5_failure
	if C.x5_flash_domain(p.Handle, p.Base, &last, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	h.score.stamps = make([]uint32, contactStorageWords(int32(last)))
	return h.err
}

func (h *services) ensureFlash(_ gamecore.Provider, slot int32) error {
	if h.score.stamps == nil {
		return errors.New("interface contact storage was not constructed")
	}
	if slot < 0 || int(slot) >= len(h.score.stamps) {
		return fmt.Errorf("contact slot %d outside active SDK roster", slot)
	}
	return nil
}
func (h *services) scoreContact(p gamecore.Provider, slot int32, op int) (bool, error) {
	if err := h.ensureFlash(p, slot); err != nil {
		return false, err
	}
	current := h.score.stamps[slot] != 0
	if op == 0 || current == (op == 1) {
		return current, nil
	}
	if op == 2 {
		h.score.stamps[slot] = 0
		return false, nil
	}
	h.score.stamps[slot] = GameMilliseconds()
	var f C.x5_failure
	if C.x5_flash_contact(C.uintptr_t(activeClient.Load().token), p.Handle, p.Base, C.int32_t(slot), &f) == 0 {
		return false, errors.New(C.GoString(&f.text[0]))
	}
	return true, Check(p)
}
