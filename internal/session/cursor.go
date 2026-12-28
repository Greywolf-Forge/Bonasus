//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "cursor.h"
#include <stdlib.h>
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"errors"
	"unsafe"
)

type CursorArt struct {
	Index      int
	Type, Path string
	Busy       bool
}

func (i *InputState) Cursor() *CursorArt {
	if i == nil {
		return nil
	}
	return i.cursor.Load()
}
func (i *InputState) TakeCursorChanges() []CursorArt {
	return i.cursorChanges.Take()
}
func (h *services) setBusy(p gamecore.Provider, busy bool) error {
	h.busy = busy
	h.cursorRevision++
	return h.selectCursor(p, cursorTag(busy))
}
func cursorTag(busy bool) string {
	if busy {
		return "CURSOR_BUSY"
	}
	return ""
}

func (h *services) updateCursor(p gamecore.Provider) (bool, error) {
	h.cursorRevision++
	var humans, over, between C.int
	var f C.x5_failure
	if C.x5_cursor_turn_v1(p.Handle, p.Base, &humans, &over, &between, &f) == 0 {
		return false, errors.New(C.GoString(&f.text[0]))
	}
	waiting := humans == 0 && over == 0 && between == 0
	if waiting && h.input != nil && h.input.focused.Load() {
		return false, nil
	}
	return true, h.selectCursor(p, cursorTag(waiting || h.busy))
}
func UpdateInterfaceCursor(p gamecore.Provider) error {
	h, e := postMenuOwner(p)
	if e != nil || !h.interfaceBits[19] {
		return e
	}
	done, e := h.updateCursor(p)
	if e == nil && done {
		h.setDirty(19, false)
	}
	return e
}
func (h *services) selectCursor(p gamecore.Provider, name string) error {
	if h.input == nil {
		return nil
	}
	var tag *C.char
	if name != "" {
		tag = C.CString(name)
		defer C.free(unsafe.Pointer(tag))
	}
	var art C.x5_cursor_art
	var failure C.x5_failure
	if C.x5_cursor_v1(p.Handle, p.Base, tag, C.int(h.pointer.mode), &art, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	if e := Check(p); e != nil {
		return e
	}
	if art.index == -1 {
		return nil
	}
	file, e := h.codePage.Decode([]byte(C.GoString(art.path)))
	if e != nil {
		return e
	}
	kind, e := h.codePage.Decode([]byte(C.GoString(art._type)))
	if e != nil {
		return e
	}
	v := CursorArt{Index: int(art.index), Type: kind, Path: file, Busy: name == "CURSOR_BUSY"}
	old := h.input.cursor.Swap(&v)
	if old == nil || *old != v {
		h.input.cursorChanges.Post(v)
	}
	return nil
}
