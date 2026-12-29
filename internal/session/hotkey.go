//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "hotkey.h"
#include <stdlib.h>
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"errors"
	"unsafe"
)

type KeyAction struct {
	Unavailable          string `json:",omitempty"`
	CloseScreenGroup     bool   `json:",omitempty"`
	OpenMenu             bool   `json:",omitempty"`
	Key, Index, Messages int
	Type                 string
	Consumed             bool
}

func actionInvoke(p gamecore.Provider, index, execute C.int, plot unsafe.Pointer, visible, cached bool) (bool, error) {
	var allowed C.int
	var f C.x5_failure
	if C.x5_invoke_action(p.Handle, p.Base, index, execute, plot, truth(visible), truth(cached), &allowed, &f) == 0 {
		return false, errors.New(C.GoString(&f.text[0]))
	}
	return allowed != 0, Check(p)
}
func keyCode(p gamecore.Provider, token string) (C.int, error) {
	var k C.int
	var f C.x5_failure
	t := C.CString(token)
	defer C.free(unsafe.Pointer(t))
	if C.x5_key_code(p.Handle, p.Base, t, &k, &f) == 0 {
		return -1, errors.New(C.GoString(&f.text[0]))
	}
	return k, Check(p)
}

func ScreenKeyCode(p gamecore.Provider, token string) (int, error) {
	code, e := keyCode(p, token)
	return int(code), e
}

type actionCatalog struct {
	visible []int32
	byKey   map[int32][]actionBinding
}

type actionBinding struct {
	id                                                             int32
	name                                                           string
	control                                                        bool
	key, alternate, priority, altPriority, modifiers, altModifiers int32
}

func readActions(p gamecore.Provider, count int) (actionCatalog, error) {
	var f C.x5_failure
	rows := make([]C.x5_action_info, count)
	if C.x5_action_catalog(p.Handle, p.Base, C.int(count), unsafe.SliceData(rows), &f) == 0 {
		return actionCatalog{}, errors.New(C.GoString(&f.text[0]))
	}
	if err := Check(p); err != nil {
		return actionCatalog{}, err
	}
	order := make([]actionPosition, count)
	for i, a := range rows {
		order[i] = actionPosition{int32(i), int32(a.subtype), int32(a.original), int32(a.order)}
	}
	orderActions(order)
	out := actionCatalog{byKey: make(map[int32][]actionBinding)}
	for _, ref := range order {
		a := rows[ref.id]
		if a.visible != 0 {
			out.visible = append(out.visible, ref.id)
		}
		if a.key < 0 && a.alt_key < 0 {
			continue
		}
		entry := actionBinding{id: ref.id, name: C.GoString(a._type), control: a.is_control != 0,
			key: int32(a.key), alternate: int32(a.alt_key), priority: int32(a.priority),
			altPriority: int32(a.alt_priority), modifiers: int32(a.modifiers), altModifiers: int32(a.alt_modifiers)}
		if entry.key >= 0 {
			out.byKey[entry.key] = append(out.byKey[entry.key], entry)
		}
		if entry.alternate >= 0 && entry.alternate != entry.key {
			out.byKey[entry.alternate] = append(out.byKey[entry.alternate], entry)
		}
	}
	return out, nil
}

func (h *services) dispatchHotkey(p gamecore.Provider, code int32, alt, shift, ctrl, controlOnly bool) (*KeyAction, error) {
	r := &KeyAction{Key: int(code), Index: -1}
	if code < 0 {
		return r, nil
	}
	var modifiers int32
	if alt {
		modifiers |= 1
	}
	if shift {
		modifiers |= 2
	}
	if ctrl {
		modifiers |= 4
	}
	threshold := int32(-1)
	var isControl bool
	for _, a := range h.actions.byKey[code] {
		primary := code == a.key && a.priority > threshold && a.modifiers == modifiers
		alternate := code == a.alternate && a.altPriority > threshold && a.altModifiers == modifiers
		if !primary && !alternate {
			continue
		}
		eligible, err := actionInvoke(p, C.int(a.id), 0, nil, false, false)
		if err != nil {
			return r, err
		}
		if eligible {
			threshold = a.priority
			r.Index = int(a.id)
			isControl = a.control
			r.Type = a.name
		}
	}
	if r.Index >= 0 && (!controlOnly || isControl) {
		return r, h.invokeKey(p, r, func() error {
			_, err := actionInvoke(p, C.int(r.Index), 1, nil, false, false)
			return err
		})
	}
	return r, nil
}

func (h *services) invokeKey(p gamecore.Provider, key *KeyAction, action func() error) error {
	if h.transport.inputBatch && h.transport.key == nil {
		h.transport.key = key
		defer func() { h.transport.key = nil }()
	}
	err := action()
	if err != nil || h.transport.inputBatch {
		return err
	}
	key.Messages, err = DrainMessages(p)
	return err
}

func HandleScreenControl(p gamecore.Provider, code int, alt, shift, ctrl bool) error {
	if err := Check(p); err != nil {
		return err
	}
	_, err := activeClient.Load().host.dispatchHotkey(p, int32(code), alt, shift, ctrl, true)
	return err
}
