//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "diplomacy_trade.h"
#include "deal.h"
int x5_trade_mark_v1(void*,int);
int x5_trade_update_v1(void*,void*,void*,int,void*,void*,void*,x5_failure*);
int x5_trade_consider_v1(void*,void*,void*,int,void*,void*,int*,x5_failure*);
int x5_trade_counter_v1(void*,void*,void*,int,void*,void*,void*,void*,void*,void*,int*,x5_failure*);
int x5_trade_peace_v1(void);
int x5_trade_resource_v1(void);
int x5_trade_gold_v1(void);
int x5_trade_per_turn_v1(void);
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

type TradeChoice struct {
	Row                          TradeItem
	Label, Heading, Icon         string
	Widget                       int32
	Denied                       bool
	Side                         int
	Selected, Dual, Gold, EndWar bool
}

func (t TradeItem) Resource() bool { return t.Item == int(C.x5_trade_resource_v1()) }
func (t TradeItem) perTurn() bool  { return t.Item == int(C.x5_trade_per_turn_v1()) }
func (t TradeItem) gold() bool {
	return t.Item == int(C.x5_trade_gold_v1()) || t.perTurn()
}
func (t TradeItem) SameSlot(other TradeItem) bool {
	return t.Item == other.Item && (t.Data == other.Data || t.gold())
}
func PeaceTrade() TradeItem { return TradeItem{Item: int(C.x5_trade_peace_v1())} }

type TradeAction uint8

const (
	TradeBrowse TradeAction = iota
	TradeConsider
	TradeCounter
	TradeAccept
	TradeReview
	TradeIncoming
)

type TradeResult struct {
	Choices  []TradeChoice
	Accepted bool
	Extra    [2][]TradeItem
}

func Negotiate(p gamecore.Provider, q DiplomacyRequest, action TradeAction) (result TradeResult, err error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return result, err
	}
	active, count, err := dealSeat(p)
	if err != nil {
		return result, err
	}
	if active < 0 || int(active) != q.Active || q.Who < 0 || q.Who >= int(count) || q.Who == q.Active || action > TradeIncoming {
		return result, errors.New("invalid or stale trade participants")
	}
	sdk := sdkDiplomacyOpening{p, h}
	ids := [2]int{q.Active, q.Who}
	rows := [2][]TradeItem{q.OurOffer, q.TheirOffer}
	var players [2]unsafe.Pointer
	lists, err := NewDiplomacyTradeLists(p)
	if lists != nil {
		defer func() { err = errors.Join(err, lists.Close(p)) }()
	}
	if err != nil {
		return result, err
	}
	var offers, inventory [2]unsafe.Pointer
	for i, id := range ids {
		players[i], err = sdk.player(id)
		if err != nil {
			return result, err
		}
		slot := DiplomacyOfferOurs + DiplomacyListSlot(i)
		for _, row := range rows[i] {
			if action != TradeReview {
				legal, e := sdk.canTrade(players[i], ids[1-i], row)
				if e != nil {
					return result, e
				}
				if !legal {
					return result, errors.New("SDK rejected a stale trade row")
				}
			}
			if err = lists.Append(p, slot, row); err != nil {
				return result, err
			}
		}
		offers[i], err = lists.borrow(p, slot)
		if err != nil {
			return result, err
		}
	}
	var f C.x5_failure
	var ok C.int
	if action == TradeConsider || action == TradeAccept {
		if len(rows[0])+len(rows[1]) == 0 {

			war, e := DiplomacyAtWar(p, q.Who)
			if e != nil || !war {
				return result, e
			}
		}
		if action == TradeConsider {
			if err = sdk.result(C.x5_trade_consider_v1(p.Handle, p.Base, players[1], active, offers[0], offers[1], &ok, &f), &f); err != nil || ok == 0 {
				return result, err
			}
		}
		a, e := copyOffer(offers[0])
		if e != nil {
			return result, e
		}
		b, e := copyOffer(offers[1])
		if e != nil {
			return result, e
		}
		h.transport.enqueue(localMessage{app: implementOffer{active, C.int32_t(q.Who), a, b}})
		result.Accepted = true
		return result, nil
	}
	for side, id := range ids {
		selected := rows[side]
		if action == TradeBrowse || action == TradeCounter {
			slot := DiplomacyInventoryOurs + DiplomacyListSlot(side)
			if err = lists.BuildInventoryFor(p, slot, id, ids[1-side]); err != nil {
				return result, err
			}
			all, e := lists.Snapshot(p, slot)
			if e != nil {
				return result, e
			}

			for i, t := range all {
				for _, v := range selected {
					if t.SameSlot(v) {
						all[i].Offering = true
						break
					}
				}
			}
			inventory[side], err = lists.borrow(p, slot)
			if err != nil {
				return result, err
			}
			for i, t := range all {
				if t.Offering {
					if C.x5_trade_mark_v1(inventory[side], C.int(i)) == 0 {
						return result, errors.New("inventory changed during selection")
					}
				}
			}
			if err = sdk.result(C.x5_trade_update_v1(p.Handle, p.Base, players[side], C.int(ids[1-side]), inventory[side], offers[side], offers[1-side], &f), &f); err != nil {
				return result, err
			}
			if action == TradeCounter {
				continue
			}
			all, e = lists.Snapshot(p, slot)
			if e != nil {
				return result, e
			}
			rows[side] = append([]TradeItem(nil), selected...)
			for _, t := range all {
				if t.Hidden || t.Offering {
					continue
				}

				rows[side] = append(rows[side], t)
			}
		}
		for i, t := range rows[side] {
			choice, e := sdk.tradeCaption(players, ids, side, t, i < len(selected), action == TradeReview)
			if e != nil {
				return result, e
			}
			result.Choices = append(result.Choices, choice)
		}
	}
	if action == TradeCounter {
		extra, e := NewDiplomacyTradeLists(p)
		if extra != nil {
			defer func() { err = errors.Join(err, extra.Close(p)) }()
		}
		if e != nil {
			return result, e
		}
		a, e := extra.borrow(p, DiplomacyOfferOurs)
		if e != nil {
			return result, e
		}
		b, e := extra.borrow(p, DiplomacyOfferTheirs)
		if e != nil {
			return result, e
		}
		if err = sdk.result(C.x5_trade_counter_v1(p.Handle, p.Base, players[1], active, offers[0], offers[1], inventory[0], inventory[1], a, b, &ok, &f), &f); err != nil || ok == 0 {
			return result, err
		}
		result.Extra[0], err = snapshotTrades(a)
		if err != nil {
			return result, err
		}
		result.Extra[1], err = snapshotTrades(b)
		if err != nil {
			return result, err
		}
		result.Accepted = true
	}
	return result, nil
}

func (s sdkDiplomacyOpening) tradeCaption(players [2]unsafe.Pointer, ids [2]int, side int, row TradeItem, offer, current bool) (TradeChoice, error) {
	receiver := side
	if offer {
		receiver = 1 - side
	}
	var out C.x5_trade_caption
	var failure C.x5_failure
	ok := C.x5_trade_caption_v1(s.p.Handle, s.p.Base, players[receiver], C.int(ids[1-receiver]), C.int(row.Item), C.int(row.Data), truth(offer), truth(current), &out, &failure)
	if out.owner != nil {
		defer C.x5_trade_caption_drop(out.owner)
	}
	if err := s.result(ok, &failure); err != nil {
		return TradeChoice{}, err
	}
	label, err := wideText(out.label, out.label_size)
	if err != nil {
		return TradeChoice{}, err
	}
	if label == "" {
		return TradeChoice{}, errors.New("SDK returned empty trade label")
	}
	heading, err := wideText(out.heading, out.heading_size)
	if err != nil {
		return TradeChoice{}, err
	}
	icon, err := s.owner.codePage.Decode([]byte(C.GoString(out.icon)))
	if err != nil {
		return TradeChoice{}, err
	}
	return TradeChoice{
		Row: row, Label: label, Heading: heading, Icon: icon, Widget: int32(out.widget),
		Side: side, Selected: offer, Dual: out.dual != 0, Gold: row.gold(), Denied: out.denied != 0, EndWar: out.end_war != 0,
	}, nil
}

func TradeGoldLimit(p gamecore.Provider, q DiplomacyRequest, choice TradeChoice) (int, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return 0, err
	}
	active, count, err := dealSeat(p)
	if err != nil {
		return 0, err
	}
	side := choice.Side
	if !choice.Row.gold() || choice.Selected || choice.Denied || side < 0 || side > 1 ||
		active < 0 || int(active) != q.Active || q.Who < 0 || q.Who >= int(count) || q.Who == q.Active {
		return 0, errors.New("invalid or stale gold trade")
	}
	ids := [2]int{q.Active, q.Who}
	sdk := sdkDiplomacyOpening{p, h}
	player, err := sdk.player(ids[side])
	if err != nil {
		return 0, err
	}
	var limit C.int
	var f C.x5_failure
	if err = sdk.result(C.x5_trade_gold_limit_v1(p.Handle, p.Base, player, C.int(ids[1-side]), C.int(choice.Row.Item), &limit, &f), &f); err != nil {
		return 0, err
	}
	if limit < 0 {
		return 0, errors.New("negative SDK gold trade limit")
	}
	return int(limit), nil
}
