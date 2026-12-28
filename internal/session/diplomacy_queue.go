//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "diplomacy_queue.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

type DiplomacyArgument struct {
	Kind   int32
	Number int32
	Real   float32
	Text   string
}

type DiplomacyRequest struct {
	Active, Who, Comment, Data int
	AIContact, Renegotiate     bool
	OurOffer, TheirOffer       []TradeItem
	Arguments                  []DiplomacyArgument
}

func OpenNextDiplomacy(p gamecore.Provider, begin func(DiplomacyRequest) error) (bool, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return false, err
	}
	focused, err := InterfaceFocused(p)
	if err != nil || focused {
		return false, err
	}
	var active, allowed C.int32_t
	var f C.x5_failure
	if C.x5_diplo_open_gate_v1(p.Handle, p.Base, &active, &allowed, &f) == 0 {
		return false, errors.New(C.GoString(&f.text[0]))
	}
	if allowed == 0 {
		return false, nil
	}
	retiring, err := InterfaceRetiring(p)
	if err != nil || retiring {
		return false, err
	}
	var front C.x5_diplo_front_v1
	if C.x5_diplo_front_v1_read(p.Handle, p.Base, active, &front, &f) == 0 {
		return false, errors.New(C.GoString(&f.text[0]))
	}
	if front.source == nil {
		return false, nil
	}
	if front.human != 0 {
		return false, errors.New("native MP diplomacy receiver is unavailable")
	}
	if h.diploScreen == nil || begin == nil {
		return false, errors.New("native SP diplomacy receiver is unbound")
	}
	request := DiplomacyRequest{Active: int(active), Who: int(front.who), Comment: int(front.comment),
		Data: int(front.data), AIContact: front.ai_contact != 0, Renegotiate: front.renegotiate != 0}
	if request.OurOffer, err = snapshotTrades(front.ours); err != nil {
		return false, err
	}
	if request.TheirOffer, err = snapshotTrades(front.theirs); err != nil {
		return false, err
	}
	request.Arguments = make([]DiplomacyArgument, int(front.arguments))
	for i := range request.Arguments {
		var a C.x5_diplo_arg_v1
		if C.x5_diplo_argument_v1(p.Handle, p.Base, front.source, C.size_t(i), &a, &f) == 0 {
			return false, errors.New(C.GoString(&f.text[0]))
		}
		value := DiplomacyArgument{Kind: int32(a.kind), Number: int32(a.number), Real: float32(a.real)}
		switch a.kind {
		case 9:
			value.Text = string(unsafe.Slice((*byte)(unsafe.Pointer(a.narrow)), int(a.size)))
		case 10:
			if value.Text, err = wideText(a.wide, a.size); err != nil {
				return false, err
			}
		}
		request.Arguments[i] = value
	}
	if err = begin(request); err != nil {
		return false, err
	}
	if err = Check(p); err != nil {
		return false, err
	}
	if C.x5_diplo_pending_v1(p.Handle, p.Base, front.source, &f) == 0 {
		return false, errors.New(C.GoString(&f.text[0]))
	}
	if err = QueueDiplomacyProcessed(p); err != nil {
		return false, err
	}
	return true, Check(p)
}
