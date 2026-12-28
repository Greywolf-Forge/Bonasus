//go:build bts319 && linux && amd64 && cgo

package script

import (
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/session"
	"errors"
	"slices"
	"strings"
)

func diploBool(v bool) uint64 {
	if v {
		return 1
	}
	return 0
}

func newConversation(q session.DiplomacyRequest) *Conversation {
	d := &Conversation{Request: q, Comment: -1, HeadAction: -1}
	d.setProposal(q.OurOffer, q.TheirOffer, false)
	d.incoming = q.AIContact && len(q.OurOffer)+len(q.TheirOffer) > 0
	return d
}

func (d *Conversation) setProposal(ours, theirs []session.TradeItem, counter bool) {
	selected := func(items []session.TradeItem) []session.TradeItem {
		rows := slices.Clone(items)
		for i := range rows {
			rows[i].Offering = true
		}
		return rows
	}
	d.Request.OurOffer, d.Request.TheirOffer = selected(ours), selected(theirs)
	d.incoming, d.submitted, d.AIOffer = false, false, counter
}

func (r *Runtime) refreshTradeChoices(d *Conversation) error {
	q := d.Request
	d.Choices = nil
	d.NegotiatingPeace, d.CeaseFire = false, ""
	action := session.TradeBrowse
	if d.CurrentDeals {
		action = session.TradeReview
		deals, e := session.CurrentDeals(r.provider)
		if e != nil {
			return e
		}
		q.OurOffer, q.TheirOffer = nil, nil
		for _, deal := range deals {
			a, b := deal.FirstTrades, deal.SecondTrades
			if deal.Second == q.Active && deal.First == q.Who {
				a, b = b, a
			} else if deal.First != q.Active || deal.Second != q.Who {
				continue
			}
			q.OurOffer = append(q.OurOffer, a...)
			q.TheirOffer = append(q.TheirOffer, b...)
		}
	} else if !d.Trading {
		if len(q.OurOffer)+len(q.TheirOffer) == 0 {
			return nil
		}
		action = session.TradeIncoming
	}
	result, e := session.Negotiate(r.provider, q, action)
	if e != nil {
		return e
	}
	d.Choices = result.Choices
	if r.textCatalog == nil {
		return errors.New("trade requires the active text catalog")
	}
	if action == session.TradeBrowse {
		if d.NegotiatingPeace, e = session.DiplomacyAtWar(r.provider, q.Who); e != nil {
			return e
		}
		if d.NegotiatingPeace && len(q.OurOffer)+len(q.TheirOffer) == 0 {
			if d.CeaseFire, e = r.textCatalog.Plain("TXT_KEY_TRADE_CEASE_FIRE_STRING"); e != nil {
				return e
			}
		}
	}
	for side, keys := range [2][2]string{{"TXT_KEY_TRADE_YOU_HAVE", "TXT_KEY_TRADE_YOU_OFFER"}, {"TXT_KEY_TRADE_PLAYER_HAS", "TXT_KEY_TRADE_PLAYER_OFFERS"}} {
		for i, key := range keys {
			var args []gametext.Argument
			if side == 1 {
				args = []gametext.Argument{{Text: d.Speaker, IsText: true}}
			}
			title, err := r.textCatalog.Format(key, args)
			if err != nil {
				return err
			}
			d.TradeHeadings[side][i] = strings.ToUpper(title)
		}
	}
	if d.TradeableItems, e = r.textCatalog.Plain("TXT_KEY_TRADEABLE_ITEMS"); e != nil {
		return e
	}
	d.ClearTable, e = r.textCatalog.Plain("TXT_KEY_TRADE_CLEAR_TABLE")
	return e
}

func (r *Runtime) handleTrade(d *Conversation, op string) (uint64, error) {
	if d.CurrentDeals || d.submitted {
		return 0, errors.New("trade requires an active proposal")
	}
	q := d.Request
	action := session.TradeConsider
	switch op {
	case "accept":
		if !d.incoming && !d.AIOffer {
			return 0, errors.New("no incoming AI offer")
		}
		action = session.TradeAccept
	case "counter":
		action = session.TradeCounter
	}

	if action == session.TradeCounter && len(q.OurOffer)+len(q.TheirOffer) == 0 {
		war, e := session.DiplomacyAtWar(r.provider, q.Who)
		if e != nil || !war {
			return 0, e
		}
		q.OurOffer = []session.TradeItem{session.PeaceTrade()}
		q.TheirOffer = slices.Clone(q.OurOffer)
	}
	result, e := session.Negotiate(r.provider, q, action)
	if e != nil || !result.Accepted {
		return 0, e
	}
	if action == session.TradeCounter {
		d.setProposal(slices.Concat(q.OurOffer, result.Extra[0]), slices.Concat(q.TheirOffer, result.Extra[1]), true)
	} else {

		d.submitted = true
	}
	return 1, nil
}

func (r *Runtime) EditOffer(d *Conversation, index, amount int) error {
	if d == nil || !d.Trading || d.CurrentDeals || d.Closed || index < 0 || index >= len(d.Choices) {
		return errors.New("retired trade selection")
	}
	choice := d.Choices[index]
	if choice.Denied && !choice.Selected {
		return nil
	}
	if choice.Gold && !choice.Selected {
		if amount <= 0 {
			return nil
		}

		limit, err := session.TradeGoldLimit(r.provider, d.Request, choice)
		if err != nil || limit == 0 {
			return err
		}
		choice.Row.Data = min(amount, limit)
	} else if amount != 0 {
		return errors.New("amount outside a gold inventory selection")
	}
	q, changed, warning := editTradeTerms(d, choice)
	if changed {
		next := *d
		next.Request = q
		if err := r.publishOffer(d, next); err != nil {
			return err
		}
	}
	if warning {
		return session.ShowPeaceTradeError(r.provider)
	}
	return nil
}

func editTradeTerms(d *Conversation, choice session.TradeChoice) (q session.DiplomacyRequest, changed, warning bool) {
	q = d.Request
	if d.NegotiatingPeace && !choice.Selected && !choice.EndWar {
		var treaty *session.TradeItem
		ending := false
		for i := range d.Choices {
			v := &d.Choices[i]
			if v.Selected {
				if !v.EndWar && v.Side != choice.Side {
					return q, false, true
				}
				ending = ending || v.EndWar
			} else if v.EndWar && v.Dual && !v.Denied {
				treaty = &v.Row
			}
		}
		if !ending {
			if treaty == nil {
				return q, false, true
			}
			q.OurOffer = append([]session.TradeItem{*treaty}, q.OurOffer...)
			q.TheirOffer = append([]session.TradeItem{*treaty}, q.TheirOffer...)
		}
	}
	offers := [2]*[]session.TradeItem{&q.OurOffer, &q.TheirOffer}
	for side, offer := range offers {
		if side != choice.Side && !choice.Dual {
			continue
		}
		*offer = slices.DeleteFunc(slices.Clone(*offer), choice.Row.SameSlot)
		if !choice.Selected {
			*offer = append(*offer, choice.Row)
		}
	}
	if d.NegotiatingPeace && choice.Selected && choice.EndWar && len(q.OurOffer)+len(q.TheirOffer) != 0 {
		q.OurOffer, q.TheirOffer = nil, nil
		return q, true, true
	}
	return q, true, false
}

func (r *Runtime) ClearOffer(d *Conversation, side int) error {
	if d == nil || !d.Trading || d.CurrentDeals || d.Closed || side < 0 || side > 1 {
		return errors.New("retired trade table")
	}
	next := *d
	if d.NegotiatingPeace {
		next.Request.OurOffer, next.Request.TheirOffer = nil, nil
	} else {
		next.Request = clearTradeSide(d.Request, d.Choices, side)
	}
	return r.publishOffer(d, next)
}

func clearTradeSide(q session.DiplomacyRequest, choices []session.TradeChoice, side int) session.DiplomacyRequest {
	lists := [2]*[]session.TradeItem{&q.OurOffer, &q.TheirOffer}
	*lists[side] = nil
	keep := slices.Clone(*lists[1-side])
	for _, choice := range choices {
		if choice.Selected && choice.Side == side && choice.Dual {
			keep = slices.DeleteFunc(keep, choice.Row.SameSlot)
		}
	}
	*lists[1-side] = keep
	return q
}

func (r *Runtime) publishOffer(d *Conversation, next Conversation) error {
	next.setProposal(next.Request.OurOffer, next.Request.TheirOffer, false)
	if err := r.converse(&next, "refresh", int64(next.Comment)); err != nil {
		return err
	}
	*d = next
	return nil
}

func (r *Runtime) RefreshConversation(d *Conversation) error {
	return r.converse(d, "refresh", int64(d.Comment))
}
