//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "font.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

type applicationRuntimeTerminal struct {
	phase   uint8
	failure error
	closed  bool
}

func BindApplicationRuntime(p gamecore.Provider) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if h.applicationRuntime != nil {
		return errors.New("application Runtime lifetime already bound")
	}

	var failure C.x5_failure
	if C.x5_text_mgr_initialize_v1(p.Handle, p.Base, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	h.applicationRuntime = &applicationRuntimeTerminal{}
	return Check(p)
}

func (h *services) closeApplicationRuntime(p gamecore.Provider) error {
	terminal := h.applicationRuntime
	if terminal == nil {

		return h.closeApplicationFonts()
	}
	if terminal.failure != nil {
		return terminal.failure
	}
	if terminal.closed {
		return nil
	}
	stop := func(err error) error {
		terminal.failure = err
		return err
	}
	for {
		switch terminal.phase {
		case 0:
			if err := h.closeArt(p); err != nil {
				return stop(err)
			}
		case 1:
			var failure C.x5_failure
			if C.x5_text_mgr_deinitialize_v1(p.Handle, p.Base, &failure) == 0 {
				return stop(errors.New(C.GoString(&failure.text[0])))
			}
		case 2:
			h.translations = nil
		case 3:
			if err := h.closeApplicationFonts(); err != nil {
				return stop(err)
			}
		case 4:
			terminal.closed = true
			return nil
		}
		terminal.phase++
	}
}
