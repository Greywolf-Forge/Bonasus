//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "pause.h"
*/
import "C"

import (
	"errors"
	"sync/atomic"

	"bonasusx5/internal/gamecore"
)

var profilerPause atomic.Bool

func (h *services) pauseKey(p gamecore.Provider, shift bool, key *KeyAction) error {
	if shift {

		profilerPause.Store(!profilerPause.Load())
		return nil
	}
	var pbem C.int
	var f C.x5_failure
	if C.x5_pbem_v1(p.Handle, p.Base, &pbem, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if pbem != 0 {
		return nil
	}
	seat, slots, err := dealSeat(p)
	if err != nil {
		return err
	}
	if seat < 0 || seat >= slots {
		return errors.New("pause requires an active player")
	}

	q := &h.transport
	if q.key == nil {
		q.key = key
		defer func() { q.key = nil }()
	}
	q.enqueue(localMessage{app: pauseMessage(seat)})
	return h.finishInput(p)
}

func gamePaused(p gamecore.Provider) (bool, error) {
	var paused C.int
	var f C.x5_failure
	if C.x5_paused_v1(p.Handle, p.Base, &paused, &f) == 0 {
		return false, errors.New(C.GoString(&f.text[0]))
	}
	return paused != 0, Check(p)
}

type pauseMessage int32

func (sender pauseMessage) execute(p gamecore.Provider) error {
	paused, err := gamePaused(p)
	if err != nil {
		return err
	}
	owner := C.int32_t(sender)
	if paused {
		owner = -1
	}
	var f C.x5_failure
	if C.x5_set_pause_v1(p.Handle, p.Base, owner, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if paused, err = gamePaused(p); err != nil || paused {
		return err
	}
	if C.x5_resume_notice_v1(C.uintptr_t(activeClient.Load().token), p.Handle, p.Base, C.int32_t(sender), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return Check(p)
}

func (m localMessage) receivesWhilePaused() bool {
	if m.sdk != nil {
		switch m.sdkType {
		case 17, 24, 34, 48, 49, 51, 53, 54, 58, 59, 83, 85, 86:
			return true
		case 15, 23, 29, 55, 56, 57, 60, 61, 62, 63, 64:
			return true
		}
		return false
	}
	switch m.app.(type) {
	case nil, *playerPacket, gameInfoMessage, pauseMessage:
		return true
	}
	return false
}

var ErrGamePaused = errors.New("simulation update requested while paused")

func (q *localTransport) beforeGameUpdate(p gamecore.Provider) error {
	if q.inputBatch || q.draining {
		return errors.New("game update inside local message dispatch")
	}
	paused, err := gamePaused(p)
	if err != nil {
		return err
	}
	if paused {
		return ErrGamePaused
	}
	if len(q.deferred) == 0 {
		return nil
	}
	q.draining = true
	defer func() { q.draining = false }()
	for len(q.deferred) > 0 {
		m := q.deferred[0]
		q.deferred[0] = localMessage{}
		q.deferred = q.deferred[1:]
		if _, err := q.deliver(p, m, true); err != nil {
			return err
		}
	}
	q.deferred = nil
	return nil
}
