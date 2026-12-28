//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "deal.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

type implementOffer struct {
	first, second C.int32_t
	ours, theirs  []C.x5_trade_row_v1
}

type cancelDeal struct {
	id            C.int32_t
	fromDiplomacy bool
}

func dealSender(token C.uintptr_t) *services {
	h := mapOwner(token)
	if h != nil && h.shuttingDown {
		h.fail(errors.New("deal message during SDK shutdown"))
		return nil
	}
	return h
}

func dealSeat(p gamecore.Provider) (active, count C.int32_t, err error) {
	active, err = readDealPlayer(p, &count)
	return
}

func readDealPlayer(p gamecore.Provider, count *C.int32_t) (C.int32_t, error) {
	var f C.x5_failure
	var active C.int32_t
	if C.x5_deal_seat_v1(p.Handle, p.Base, &active, count, &f) == 0 {
		return 0, errors.New(C.GoString(&f.text[0]))
	}
	return active, nil
}

func copyOffer(raw unsafe.Pointer) ([]C.x5_trade_row_v1, error) {
	n := C.x5_trade_count_v1(raw)
	if n < 0 {
		return nil, errors.New("negative SDK offer length")
	}
	rows := make([]C.x5_trade_row_v1, int(n))
	if C.x5_trade_copy_v1(raw, unsafe.SliceData(rows), n) == 0 {
		return nil, errors.New("SDK offer length differs from its list")
	}
	return rows, nil
}

//export x5_send_offer_v1
func x5_send_offer_v1(token C.uintptr_t, other C.int32_t, ours, theirs unsafe.Pointer) {
	h := dealSender(token)
	if h == nil {
		return
	}
	active, count, err := dealSeat(activeClient.Load().provider)
	if err != nil {
		h.fail(err)
		return
	}
	if active == -1 {
		return
	}
	if active < 0 || active >= count || other < 0 || other >= count || active == other {
		h.fail(errors.New("invalid players for a local deal"))
		return
	}
	a, err := copyOffer(ours)
	if err != nil {
		h.fail(err)
		return
	}
	b, err := copyOffer(theirs)
	if err != nil {
		h.fail(err)
		return
	}
	h.transport.enqueue(localMessage{app: implementOffer{active, other, a, b}})
}

func (m implementOffer) execute(p gamecore.Provider) error {
	var f C.x5_failure
	if C.x5_deal_apply_v1(p.Handle, p.Base, m.first, m.second,
		unsafe.SliceData(m.ours), C.int32_t(len(m.ours)),
		unsafe.SliceData(m.theirs), C.int32_t(len(m.theirs)), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return nil
}

//export x5_send_cancel_v1
func x5_send_cancel_v1(token C.uintptr_t, id, fromDiplomacy C.int32_t) {
	if h := dealSender(token); h != nil {
		h.transport.enqueue(localMessage{app: cancelDeal{id, fromDiplomacy != 0}})
	}
}

func (m cancelDeal) execute(p gamecore.Provider) error {
	var f C.x5_failure
	var deal unsafe.Pointer
	var first, second C.int32_t
	if C.x5_deal_find_v1(p.Handle, p.Base, m.id, &deal, &first, &second, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if deal == nil {
		return nil
	}
	if C.x5_deal_kill_v1(p.Handle, p.Base, deal, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if err := Check(p); err != nil || !m.fromDiplomacy {
		return err
	}
	screen := activeClient.Load().host.diploScreen
	if screen == nil {
		return nil
	}
	v := screen.latest.Load()
	if v == nil || !v.open {
		return nil
	}
	active, _, err := dealSeat(p)
	if err != nil {
		return err
	}
	return screen.restartDealConversation(v.counterpart, int(active), int(first), int(second))
}

func (s *DiplomacyScreen) restartDealConversation(partner, active, first, second int) error {
	if !(active == first && partner == second || active == second && partner == first) {
		return nil
	}
	if s.RestartAfterDeal == nil {
		return errors.New("cancelled deal requires the live diplomacy screen restart receiver")
	}
	return s.RestartAfterDeal(partner)
}

type TradeItem struct {
	Item, Data       int
	Offering, Hidden bool
}

type DealSnapshot struct {
	ID, InitialTurn, First, Second int
	FirstTrades, SecondTrades      []TradeItem
}

func snapshotTrades(raw unsafe.Pointer) ([]TradeItem, error) {
	rows, err := copyOffer(raw)
	if err != nil {
		return nil, err
	}
	items := make([]TradeItem, len(rows))
	for i, row := range rows {
		items[i] = TradeItem{int(row.item), int(row.data), row.offering != 0, row.hidden != 0}
	}
	return items, nil
}

func CurrentDeals(p gamecore.Provider) ([]DealSnapshot, error) {
	if _, err := postMenuOwner(p); err != nil {
		return nil, err
	}
	var deals []DealSnapshot
	var index C.int32_t
	for start := C.int32_t(1); ; start = 0 {
		var f C.x5_failure
		var view C.x5_deal_view_v1
		var found C.int32_t
		if C.x5_deal_iter_v1(p.Handle, p.Base, start, &index, &view, &found, &f) == 0 {
			return nil, errors.New(C.GoString(&f.text[0]))
		}
		if found == 0 {
			return deals, nil
		}
		first, err := snapshotTrades(view.first_trades)
		if err != nil {
			return nil, err
		}
		second, err := snapshotTrades(view.second_trades)
		if err != nil {
			return nil, err
		}
		deals = append(deals, DealSnapshot{
			ID: int(view.id), InitialTurn: int(view.turn),
			First: int(view.first), Second: int(view.second),
			FirstTrades: first, SecondTrades: second,
		})
	}
}
