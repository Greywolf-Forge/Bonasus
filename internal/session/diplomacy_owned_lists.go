//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "diplomacy_owned_lists.h"
*/
import "C"

import (
	"bonasusx5/internal/platform"
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

type DiplomacyListSlot uint8

const (
	DiplomacyInventoryOurs DiplomacyListSlot = iota
	DiplomacyInventoryTheirs
	DiplomacyOfferOurs
	DiplomacyOfferTheirs
)

type DiplomacyTradeLists struct{ storage *diplomacyTradeStorage }

type diplomacyTradeStorage struct {
	provider gamecore.Provider
	owner    *services
	raw      unsafe.Pointer
}

func NewDiplomacyTradeLists(p gamecore.Provider) (*DiplomacyTradeLists, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	var raw unsafe.Pointer
	var f C.x5_failure
	ok := C.x5_diplo_owned_lists_new_v1(p.Handle, p.Base, &raw, &f)
	var out *DiplomacyTradeLists
	if raw != nil {
		out = &DiplomacyTradeLists{storage: &diplomacyTradeStorage{p, h, raw}}
	}
	if ok == 0 {
		return out, errors.New(C.GoString(&f.text[0]))
	}
	if raw == nil {
		return nil, errors.New("owned diplomacy list constructor returned no storage")
	}
	return out, Check(p)
}

func (l *DiplomacyTradeLists) current(p gamecore.Provider) (*diplomacyTradeStorage, error) {
	if l == nil || l.storage == nil || l.storage.raw == nil {
		return nil, errors.New("owned diplomacy lists are absent or closed")
	}
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if l.storage.provider != p || l.storage.owner != h {
		return nil, errors.New("owned diplomacy lists changed SDK owner")
	}
	return l.storage, nil
}

func (l *DiplomacyTradeLists) borrow(p gamecore.Provider, slot DiplomacyListSlot) (unsafe.Pointer, error) {
	s, err := l.current(p)
	if err != nil {
		return nil, err
	}
	if slot > DiplomacyOfferTheirs {
		return nil, errors.New("unknown owned diplomacy list member")
	}
	return C.x5_diplo_owned_list_borrow_v1(s.raw, C.int32_t(slot)), nil
}

func (l *DiplomacyTradeLists) Snapshot(p gamecore.Provider, slot DiplomacyListSlot) ([]TradeItem, error) {
	raw, err := l.borrow(p, slot)
	if err != nil {
		return nil, err
	}
	return snapshotTrades(raw)
}

func (l *DiplomacyTradeLists) Append(p gamecore.Provider, slot DiplomacyListSlot, row TradeItem) error {
	s, err := l.current(p)
	if err != nil {
		return err
	}
	if slot > DiplomacyOfferTheirs {
		return errors.New("unknown owned diplomacy list member")
	}
	item, err := openingSigned(row.Item)
	if err != nil {
		return err
	}
	data, err := openingSigned(row.Data)
	if err != nil {
		return err
	}
	value := C.x5_trade_row_v1{item: item, data: data}
	if row.Offering {
		value.offering = 1
	}
	if row.Hidden {
		value.hidden = 1
	}
	var f C.x5_failure
	if C.x5_diplo_owned_list_append_v1(p.Handle, p.Base, s.raw, C.int32_t(slot), value, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return Check(p)
}

func (l *DiplomacyTradeLists) BuildInventoryFor(p gamecore.Provider, slot DiplomacyListSlot, who, other int) error {
	s, err := l.current(p)
	if err != nil {
		return err
	}
	if slot != DiplomacyInventoryOurs && slot != DiplomacyInventoryTheirs {
		return errors.New("SDK trade table requires an inventory member")
	}
	otherID, err := openingSigned(other)
	if err != nil {
		return err
	}
	q := sdkDiplomacyOpening{p: p, owner: s.owner}
	receiver, err := q.player(who)
	if err != nil {
		return err
	}
	var f C.x5_failure
	if C.x5_diplo_owned_list_build_v1(p.Handle, p.Base, receiver, otherID, s.raw, C.int32_t(slot), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return Check(p)
}

func (l *DiplomacyTradeLists) Clear(p gamecore.Provider) error {
	s, err := l.current(p)
	if err != nil {
		return err
	}
	C.x5_diplo_owned_lists_clear_v1(s.raw)
	return Check(p)
}

func (l *DiplomacyTradeLists) Close(p gamecore.Provider) error {
	if l == nil || l.storage == nil || l.storage.raw == nil {
		return nil
	}
	s := l.storage
	client := activeClient.Load()

	if client == nil || client.provider != p || s.provider != p || client.host != s.owner ||
		client.host.tid != platform.ThreadID() || !client.host.opened || client.host.closed || !client.host.postMenu {
		return errors.New("owned diplomacy list cleanup outside the live SDK owner")
	}
	C.x5_diplo_owned_lists_close_v1(s.raw)
	s.raw = nil
	return nil
}
