//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
)

func OpenTradeGold(p gamecore.Provider, q DiplomacyRequest, choice TradeChoice, apply func(int) error) error {
	limit, err := TradeGoldLimit(p, q, choice)
	if err != nil {
		return err
	}
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	f, err := h.tradeGoldPopup(choice.Side, choice.Row.perTurn(), limit, apply)
	if err != nil {
		return err
	}
	return h.launchAppForm(p, f)
}

func (h *services) tradeGoldPopup(side int, perTurn bool, limit int, apply func(int) error) (*sdkForm, error) {
	if h.nextForm == math.MaxUint64 || apply == nil || side < 0 || side > 1 || limit < 0 || limit > math.MaxInt32 {
		return nil, errors.New("invalid gold trade popup")
	}
	keys := [2]string{"TXT_KEY_TRADE_GOLD_TO_OFFER", "TXT_KEY_TRADE_GOLD_FROM_THEM"}
	if perTurn {
		keys = [2]string{"TXT_KEY_TRADE_GPT_TO_OFFER", "TXT_KEY_TRADE_GPT_FROM_THEM"}
	}
	header, err := h.translations.Plain("TXT_KEY_TRADE_TITLE_GOLD")
	if err != nil {
		return nil, err
	}
	question, err := h.translations.Plain(keys[side])
	if err != nil {
		return nil, err
	}
	ok, err := h.defaultOK()
	if err != nil {
		return nil, err
	}
	spin := &gfc.SpinBox{Increment: 1, Maximum: float32(limit)}
	if side == 1 {
		spin.Value = spin.Maximum
	}
	f := &sdkForm{view: gfc.PopupForm{
		Serial: h.nextForm + 1, State: 0, SDKBuilt: true, Header: header, HeaderAlign: 4,
		Content: []gfc.PopupElement{
			{Kind: "Body", Text: question, Align: 4},
			{Kind: "SpinBox", Spin: spin},
		},
	}}
	f.view.AddButton(ok)
	f.reply = func(_ int32, input gfc.FormInput) error {
		amount, present := input.Spins[0]
		if !present {
			return gfc.ErrRetiredScreenInput
		}
		if amount <= 0 || limit == 0 {
			return nil
		}
		return apply(min(int(amount), limit))
	}
	return f, nil
}
