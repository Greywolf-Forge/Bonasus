//go:build bts319 && linux && amd64 && cgo

package script

import (
	"bonasusx5/internal/session"
	"errors"
	"fmt"
)

type Reply struct {
	Comment, Data1, Data2 int32
	Text                  string
	Disabled              bool
}

type Conversation struct {
	refreshing, incoming, submitted bool
	Mood, Religion, Model, Backdrop string
	Civics                          []string
	Request                         session.DiplomacyRequest
	Speaker, Civilization, Button   string
	Comment                         int32
	Text                            string
	Replies                         []Reply
	Closed, War                     bool
	Trading, CurrentDeals, AIOffer  bool
	NegotiatingPeace                bool
	CeaseFire                       string
	Participant                     string
	Choices                         []session.TradeChoice
	TradeHeadings                   [2][2]string
	TradeableItems, ClearTable      string
	HeadAction                      int32
	HeadRevision                    uint64
}

func (r *Runtime) BeginConversation(q session.DiplomacyRequest) (*Conversation, error) {
	d := newConversation(q)
	return d, r.converse(d, "beginDiplomacy", int64(q.Comment), 0)
}

func (r *Runtime) ReplyConversation(d *Conversation, i int) error {
	if d == nil || d.Closed || i < 0 || i >= len(d.Replies) {
		return errors.New("retired diplomacy response")
	}
	a := d.Replies[i]
	if a.Disabled {
		return errors.New("unavailable diplomacy response")
	}
	return r.converse(d, "handleUserResponse", int64(a.Comment), int64(a.Data1), int64(a.Data2))
}

func (r *Runtime) converse(d *Conversation, method string, values ...int64) error {
	if r.tabs == nil || r.diplomacy != nil {
		return errors.New("diplomacy requires an idle GFC owner")
	}
	next := *d
	next.refreshing = method == "refresh"
	next.Replies = nil
	r.diplomacy = &next
	defer func() { r.diplomacy = nil }()
	const mod = "CvDiplomacyInterface"
	if err := r.Import(mod); err != nil {
		return err
	}
	var err error
	if method == "beginDiplomacy" && len(next.Request.Arguments) != 0 {
		err = r.beginDiplomacyArgs(next.Request)
	} else {
		err = r.invokeMember(mod, method, values, true, nil)
	}
	if err != nil {
		return err
	}
	if !next.Closed && (next.Text == "" || next.Comment < 0 || len(next.Replies) == 0) {
		return errors.New("incomplete diplomacy script output")
	}
	if !next.Closed {
		if err := r.refreshTradeChoices(&next); err != nil {
			return err
		}
	}
	*d = next
	return nil
}

func (r *Runtime) diplomacyCall(op string, a []any) (uint64, error) {
	d := r.diplomacy
	if d == nil {
		return 0, errors.New("CyDiplomacy outside conversation callback")
	}

	var nums [3]int32
	var label string
	count, hasText := 0, false
	switch op {
	case "comment", "action", "show", "setAI":
		count = 1
	case "event":
		count = 3
	case "startTrade", "offerPresent", "offerItem", "offerData", "offerOffering", "offerHidden":
		count = 2
	case "ai", "participant":
		hasText = true
	case "reply":
		count, hasText = 3, true
	}
	n := count
	if hasText {
		n++
	}
	if op == "reply" {
		n++
	}
	if op == "comment" {
		n += 5
		if len(a) < n {
			return 0, fmt.Errorf("CyDiplomacy comment expected at least %d arguments, got %d", n, len(a))
		}
	} else if len(a) != n {
		return 0, fmt.Errorf("CyDiplomacy %s expected %d arguments, got %d", op, n, len(a))
	}
	for i := 0; i < count; i++ {
		v, ok := a[i].(int32)
		if !ok {
			return 0, fmt.Errorf("CyDiplomacy %s argument %d is %T, need int32", op, i, a[i])
		}
		nums[i] = v
	}
	if hasText {
		v, ok := a[count].(string)
		if !ok {
			return 0, fmt.Errorf("CyDiplomacy %s text is %T", op, a[count])
		}
		label = v
	}
	switch op {
	case "who":
		return uint64(d.Request.Who), nil
	case "refreshing":
		return diploBool(d.refreshing), nil
	case "current":
		return uint64(d.Comment), nil
	case "clear":
		d.Replies = nil
	case "ai":
		d.Text = label
	case "comment":
		speaker, ok := a[1].(string)
		civ, civOK := a[2].(string)
		button, artOK := a[3].(string)
		if !ok || !civOK || !artOK {
			return 0, errors.New("invalid diplomacy speaker metadata")
		}
		var items []string
		for _, raw := range a[4:] {
			value, ok := raw.(string)
			if !ok {
				return 0, errors.New("invalid diplomacy header value")
			}
			items = append(items, value)
		}
		d.Mood, d.Religion, d.Civics = items[0], items[1], items[2:]
		d.Speaker, d.Civilization, d.Button = speaker, civ, button
		d.Comment = nums[0]
	case "reply":
		kind, ok := a[4].(string)
		if !ok || kind == "" {
			return 0, errors.New("missing diplomacy response type")
		}
		d.Replies = append(d.Replies, Reply{Comment: nums[0], Data1: nums[1], Data2: nums[2], Text: label})
	case "participant":
		d.Participant = label
	case "event":
		return 0, session.QueueDiplomacyEvent(r.provider, d.Request.Who, int(nums[0]), int(nums[1]), int(nums[2]))
	case "data":
		return uint64(uint32(d.Request.Data)), nil
	case "startTrade":
		d.Trading = true
		d.CurrentDeals = nums[1] != 0
	case "show":
		d.CurrentDeals = nums[0] == 0
	case "oursEmpty":
		return diploBool(len(d.Request.OurOffer) == 0), nil
	case "theirsEmpty":
		return diploBool(len(d.Request.TheirOffer) == 0), nil
	case "offerPresent", "offerItem", "offerData", "offerOffering", "offerHidden":

		sides := [2][]session.TradeItem{d.Request.OurOffer, d.Request.TheirOffer}
		side, index := nums[0], nums[1]
		if side < 0 || int(side) >= len(sides) {
			return 0, fmt.Errorf("invalid trade side %d", side)
		}
		present := index >= 0 && int(index) < len(sides[side])
		if op == "offerPresent" {
			return diploBool(present), nil
		}
		if !present {
			return 0, fmt.Errorf("missing trade item %d on side %d", index, side)
		}
		row := sides[side][index]
		switch op {
		case "offerItem":
			return uint64(uint32(row.Item)), nil
		case "offerData":
			return uint64(uint32(row.Data)), nil
		case "offerOffering":
			return diploBool(row.Offering), nil
		case "offerHidden":
			return diploBool(row.Hidden), nil
		}
	case "tribute":
		for _, t := range d.Request.TheirOffer {
			if !t.Resource() {
				return 0, nil
			}
		}
		return 1, nil
	case "aiOffer":
		return diploBool(d.AIOffer), nil
	case "setAI":
		d.AIOffer = nums[0] != 0
	case "accept", "offer", "counter":
		return r.handleTrade(d, op)
	case "endTrade":
		d.Trading, d.CurrentDeals = false, false
		d.setProposal(nil, nil, false)
	case "close":
		d.Closed = true
	case "war":
		d.War = true
		d.Closed = true
	case "action":
		d.HeadAction = nums[0]
		d.HeadRevision++
	case "atWar":
		yes, e := session.DiplomacyAtWar(r.provider, d.Request.Who)
		if yes {
			return 1, e
		}
		return 0, e
	case "annual":
		deals, e := session.CurrentDeals(r.provider)
		if e != nil {
			return 0, e
		}
		x, y := d.Request.Active, d.Request.Who
		for _, v := range deals {
			if v.First == x && v.Second == y || v.First == y && v.Second == x {
				for _, side := range [][]session.TradeItem{v.FirstTrades, v.SecondTrades} {
					for _, item := range side {
						annual, err := r.annualTrade(item.Item)
						if err != nil {
							return 0, err
						}
						if annual {
							return 1, nil
						}
					}
				}
			}
		}
	default:
		return 0, fmt.Errorf("unknown CyDiplomacy operation %s", op)
	}
	return 0, nil
}
