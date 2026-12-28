//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
)

type worldContact struct {
	screen        session.DiplomacyScreen
	runtime       *script.Runtime
	conversation  *script.Conversation
	dialog        uint64
	page, replies int
	folded        tradeFolds
	refresh       bool
}

func (o *worldOverlay) withContact(p gamecore.Provider, rt *script.Runtime, run func() error) error {
	c := &o.contact
	c.runtime = rt
	c.screen.UpdateAttitude = func(force bool) error {
		c.refresh = c.dialog != 0
		return nil
	}
	defer func() { c.runtime = nil; c.screen.Publish(false, -1) }()
	return session.WithDiplomacyScreen(p, &c.screen, run)
}

func (o *worldOverlay) openContact(p gamecore.Provider) error {
	c := &o.contact
	if c.runtime == nil || c.dialog != 0 {
		return nil
	}
	_, err := session.OpenNextDiplomacy(p, func(q session.DiplomacyRequest) error {
		request, _, accepted, e := session.ResolveDiplomacyOpening(p, q)
		if e != nil {
			return e
		}
		if !accepted {

			return nil
		}
		c.page, c.replies, c.folded = 0, 0, nil
		c.screen.Publish(true, request.Who)
		next, e := c.runtime.BeginConversation(request)
		if e == nil {
			e = o.presentContact(p, next)
		}
		if e != nil {
			c.screen.Publish(false, -1)
			return e
		}
		return session.RefreshConversationHUD(p)
	})
	return err
}

func (o *worldOverlay) contactKey(p gamecore.Provider, rt *script.Runtime, key session.GroundKey) (*session.KeyAction, error) {
	return session.HandleConversationKey(p, key, func(code int) (bool, error) {
		return rt.DispatchScreenKey(code, key)
	}, func() error {

		c := &o.contact
		if n := len(c.conversation.Replies); n > 0 {
			return o.replyContact(p, n-1)
		}
		next := *c.conversation
		next.Closed = true
		return o.presentContact(p, &next)
	})
}

func (o *worldOverlay) presentContact(p gamecore.Provider, next *script.Conversation) (err error) {
	c := &o.contact
	owner := &o.controls
	if err = owner.Begin(); err != nil {
		return err
	}
	var id uint64
	defer func() {
		err = errors.Join(err, owner.Finish(err == nil))
		if err == nil {
			c.dialog = id
			c.conversation = next
			if next.Closed {
				c.screen.Publish(false, -1)
				c.conversation = nil
				err = session.RefreshConversationHUD(p)
			}
		}
	}()
	if c.dialog != 0 {
		if _, err = owner.Invoke(c.dialog, "destroy", nil); err != nil {
			return err
		}
	}
	if next.Closed {
		return nil
	}
	width, height := owner.ClientSize()
	if width <= 0 || height <= 0 {
		return errors.New("missing diplomacy viewport")
	}
	model, backdrop, motion, e := session.SpeakerPortrait(p, next.Request, next.HeadAction, next.HeadRevision)
	if e != nil {
		return e
	}
	next.Model, next.Backdrop = model, backdrop
	settings, e := session.EngineSettings(p)
	if e != nil {
		return e
	}
	bounds, nodes, err := contactLayout(settings, next, width, height, c.page, c.replies, c.folded, c.runtime.MeasureText)
	if err != nil {
		return err
	}
	for i := range nodes {
		if nodes[i].PortraitModel != "" {
			nodes[i].PortraitMotion = motion
		}
	}
	id, err = owner.CreateConversationRoot(bounds, nodes)
	return err
}

func contactHeaderWidths(width, title, count, icon int32, religion bool) (int32, int32, []int32, error) {
	const gap = 8
	available := width - 2*gap - 2*gap
	if religion {
		available -= icon + gap
	}
	gaps := 2 * max(0, count-1)
	rows := []gfc.BoxMeasure{
		{Minimum: title, Preferred: title, Maximum: math.MaxInt32},
		{Minimum: 1, Preferred: 1, Maximum: math.MaxInt32, Expand: true},
		{Minimum: gaps, Preferred: count*icon + gaps, Maximum: math.MaxInt32, Expand: true},
	}
	outer, err := gfc.AllocateBoxAxis(rows, available)
	if err != nil {
		return 0, 0, nil, err
	}
	cells, _, err := gfc.AllocateBoxAxisMode(make([]gfc.BoxMeasure, count), outer[2]-gaps, 5)
	return outer[0], width - gap - outer[2], cells, err
}

const widgetLeaderhead = 0x9a

func contactLayout(settings *presentation.EngineSettings, next *script.Conversation, w, h int32, page, replies int, folded tradeFolds, measure func(string) (int32, error)) (gfc.Rect, []gfc.Node, error) {
	scale, err := readContactScale(settings)
	if err != nil {
		return gfc.Rect{}, nil, err
	}
	const margin = 8
	const row = 31
	const speakerReserve = 170
	trade := next.Trading || len(next.Choices) != 0
	sx, sy := scale.horizontal, scale.vertical
	canvas := min(w, sx(1024))
	width := min(canvas, sx(481))
	center := sx(271)
	sideWidth, sides := sx(258), [2]int32{sx(758), sx(7)}
	if canvas < sx(1024) {

		if trade {
			width = min(width, canvas/2)
		}
		center = (canvas - width) / 2
		sideWidth = center - 2*margin + 1
		sides = [2]int32{canvas - margin - sideWidth, margin}
	}

	frameWidth := min(width, sy(353)+128)
	frameX := int32((1024*scale.x-float32(frameWidth))/2) - center
	if canvas < sx(1024) {
		frameX = (width - frameWidth) / 2
	}
	leftEdge := (w - canvas) / 2
	if !trade {
		leftEdge += center
		canvas, center = width, 0
	}
	greeting := sy(82)
	replyTop := greeting + 2*margin
	replyRows := max(1, int((h-speakerReserve-replyTop-72)/row))
	paged := len(next.Replies) > replyRows
	height := max(sy(232), replyTop+margin+int32(min(replyRows, len(next.Replies)))*row)
	if paged {
		height += row
	}
	y := max(0, min((h-sy(768))/2+sy(523), h-height))
	speakerHeight := min(sy(505), y)
	bounds := gfc.Rect{X: leftEdge, Y: y - speakerHeight, Width: canvas, Height: height + speakerHeight}
	var nodes []gfc.Node
	add := func(kind, name, style, text string, x, y, dx, dy int32) *gfc.Node {
		nodes = append(nodes, gfc.Node{Parent: -1, Kind: kind, Name: name, Style: style, Text: text, Bounds: &gfc.Rect{X: center + x, Y: y, Width: dx, Height: dy}})
		return &nodes[len(nodes)-1]
	}
	const skin = "SF_CtrlTheme_Civ4_Control_Panel_Dip_"
	const label = "GFC_Control_StandardLabel_Style"
	header := sy(43)
	if speakerHeight > header {
		add("Panel", "Header", skin+"CenterTop_Style", "", 0, 0, width, header)
		frameTop := sy(61) - sy(18)
		frameHeight := min(sy(452)+10, speakerHeight-frameTop)
		add("Panel", "Frame", skin+"CenterMiddle_Style", "", frameX, frameTop, frameWidth, frameHeight)
		if next.Button != "" && frameHeight > 10 {
			size := min(sy(353), frameWidth, (frameHeight-10)*4/5)
			pic := add("Image", "Portrait", "", next.Button, frameX+(frameWidth-size)/2, frameTop+5, size, frameHeight-10)
			pic.PortraitModel, pic.PortraitBackdrop = next.Model, next.Backdrop

			pic.WidgetAction = &gfc.WidgetAction{Type: widgetLeaderhead, Data1: int32(next.Request.Who), Data2: int32(next.Request.Active)}
		}
		left := int32(8)
		iconY := (header - scale.icon) / 2
		if next.Religion != "" {
			add("Image", "Religion", "", next.Religion, left, iconY, scale.icon, scale.icon)
			left += scale.icon + 8
		}
		var count int32
		for _, icon := range next.Civics {
			if icon != "" {
				count++
			}
		}
		heading := next.Speaker
		if next.Civilization != "" {
			heading += " - " + next.Civilization
		}
		if next.Mood != "" {
			heading += " (" + next.Mood + ")"
		}
		heading = "<font=3b>" + heading + "</font>"
		advance, err := measure(heading)
		if err != nil {
			return gfc.Rect{}, nil, err
		}
		textWidth, x, cells, err := contactHeaderWidths(width, advance, count, scale.icon, next.Religion != "")
		if err != nil {
			return gfc.Rect{}, nil, err
		}
		const line = 22
		add("Label", "Partner", label, heading, left, header/2-line/2, min(textWidth, width-left), line)
		for i, icon := range next.Civics {
			if icon != "" {
				if cells[0] > 0 {
					add("Image", "Civic"+strconv.Itoa(i), "", icon, x, iconY, min(scale.icon, cells[0]), scale.icon).StretchImage = true
				}
				x += cells[0] + 2
				cells = cells[1:]
			}
		}
	}
	add("Panel", "Exchange", skin+"Bottom_Style", "", 0, speakerHeight, width, height)
	inner := width - 2*margin
	add("Panel", "Greeting", "SF_CtrlTheme_Civ4_Control_Panel_Tan15_Style", "", margin, speakerHeight+8, inner, greeting)
	statement := add("Label", "Statement", label, next.Text, 16, speakerHeight+16, inner-16, greeting-16)
	statement.LabelWrapWidth = inner - 16
	statement.Flags = []string{"CF_LABEL_TOP"}
	button := func(key, text string, x, y, dx int32) *gfc.Node {
		b := add("Button", key, "GFC_Control_LabelButton_Style", text, x, y, dx, row)
		b.Action = gfc.Callback{Module: "CvDiplomacyInterface", Function: "refresh", Payload: key}
		return b
	}
	pager := func(prefix string, page, total int, x, top, dx int32) {
		arrow := min(int32(70), (dx-66)/2)
		button(prefix+"Prev", "<", x+margin, top, arrow).Disabled = page == 0
		button(prefix+"Next", ">", x+dx-margin-arrow, top, arrow).Disabled = page+1 >= total
		add("Label", prefix+"Number", label, strconv.Itoa(page+1)+" / "+strconv.Itoa(total), x+margin+arrow, top, dx-2*(margin+arrow), 28).Flags = []string{"CF_LABEL_HCENTER"}
	}
	top := speakerHeight + replyTop
	if trade {

		var lists [2][2][]int
		for i, choice := range next.Choices {
			section := 0
			if choice.Selected {
				section = 1
			}
			lists[choice.Side][section] = append(lists[choice.Side][section], i)
		}
		const bar = 28
		pages := 1
		var pagerX, pagerY int32
		for side, sections := range lists {
			x := sides[side] - center
			for section, indices := range sections {
				name := "Inventory" + strconv.Itoa(side)
				style, start, extent := "Top", int32(0), speakerHeight
				if section == 1 {
					name = "Offer" + strconv.Itoa(side)
					style, start, extent = "Bottom", speakerHeight, height
				}
				add("Panel", name, skin+style+"_Style", "", x, start, sideWidth, extent)
				add("Panel", name+"Header", skin+"SidesHeader"+style+"_Style", "", x, start, sideWidth, bar)
				title := add("Label", name+"Title", "SF_CtrlTheme_Civ4_Control_Label_StoneAlt_Style", next.TradeHeadings[side][section], x, start, sideWidth, bar)
				title.Flags = []string{"CF_LABEL_HCENTER"}
				first := start + bar
				if section == 1 && len(indices) == 0 && next.CeaseFire != "" {
					add("Label", name+"CeaseFire", label, next.CeaseFire, x+2, first, sideWidth-4, 25)
				}

				if section == 0 {
					add("Label", name+"Group", label, next.TradeableItems, x+2, first, sideWidth-4, 25)
					first += 25
				}
				end := start + extent - 4
				if section == 1 && len(indices) > 0 && next.Trading && !next.CurrentDeals && next.ClearTable != "" {
					end -= row
					key := "Clear" + strconv.Itoa(side)
					b := add("Button", key, "GFC_Control_StandardButton_Style", next.ClearTable, x+44, end, sideWidth-88, row)
					b.Action = gfc.Callback{Module: "CvDiplomacyInterface", Function: "refresh", Payload: key}
				}
				column := tradePages(next.Choices, indices, folded, end-first)
				view := 0
				if len(column) > 1 {
					column = tradePages(next.Choices, indices, folded, end-first-row)
					if len(column) > pages {
						pages, pagerX, pagerY = len(column), x, end-row
					}
					view = page
				}
				if view >= len(column) {
					continue
				}
				ty := first
				for j, line := range column[view] {
					i := line.index
					item := next.Choices[i]
					key := strconv.Itoa(i)
					h := line.height
					y := ty
					ty += h
					tx, dx := x, sideWidth
					bindHelp := func(n *gfc.Node) {
						n.WidgetAction = &gfc.WidgetAction{Type: item.Widget, Data1: int32(item.Row.Item), Data2: int32(item.Row.Data)}
						n.WidgetOption = item.Side == 1
					}
					if !next.Trading || next.CurrentDeals {
						if item.Icon != "" {
							bindHelp(add("Image", "TermIcon"+key, "", item.Icon, tx+2, y+1, h-2, h-2))
							tx, dx = tx+h, dx-h
						}
						bindHelp(add("Label", "Term"+key, label, item.Label, tx+2, y, dx-4, h))
						continue
					}
					cell := &gfc.TreeCell{Width: dx, Alternate: j%2 == 0, Icon: item.Icon}
					control, caption := "Trade"+key, item.Label
					if !item.Selected {
						cell.Depth = 1
						if line.branch {
							cell.Branch, cell.Collapsed, cell.Icon = true, folded[groupOf(item)], ""
							control, caption, dx = "Group"+key, item.Heading, 24
						} else if item.Heading != "" {
							cell.Depth++
						}
					}
					denied := !line.branch && !item.Selected && item.Denied
					if denied {
						caption = "<color=255,0,0,255>" + caption + "</color>"
					}
					b := add("Button", control, "GFC_Control_StandardTreeTable_Style", caption, tx, y, dx, h)
					b.TreeCell, b.Disabled = cell, denied
					if !line.branch {
						bindHelp(b)
					}
					b.Action = gfc.Callback{Module: "CvDiplomacyInterface", Function: "refresh", Payload: control}
				}
			}
		}
		if pages > 1 {
			pager("Items", page, pages, pagerX, pagerY, sideWidth)
		}
	}
	for i := replies * replyRows; i < min(len(next.Replies), (replies+1)*replyRows); i++ {
		reply := next.Replies[i]
		key := strconv.Itoa(i)
		b := add("Button", "Reply"+key, "GFC_Control_LabelButton_Style", reply.Text, margin, top+int32(i%replyRows)*row, inner, row)
		b.Action = gfc.Callback{Module: "CvDiplomacyInterface", Function: "handleUserResponse", Payload: key}
		b.Disabled = reply.Disabled
	}
	if paged {
		pager("Replies", replies, (len(next.Replies)+replyRows-1)/replyRows, 0, top+int32(replyRows)*row, width)
	}
	return bounds, nodes, nil
}

func (o *worldOverlay) respondContact(p gamecore.Provider, event gfc.Input) error {
	c := &o.contact
	if err := o.controls.Begin(); err != nil {
		return err
	}
	a, e := o.controls.AcceptInput(event)
	finish := o.controls.Finish(e == nil)
	if onlyErrorCause(e, gfc.ErrRetiredScreenInput) {
		return finish
	}
	if err := errors.Join(e, finish); err != nil {
		return err
	}
	if a.Kind != "Button" {
		return nil
	}
	payload := a.Callback.Payload
	if a.Callback.Function == "refresh" {
		next := *c.conversation
		switch payload {
		case "RepliesNext":
			c.replies++
		case "RepliesPrev":
			c.replies = max(0, c.replies-1)
		case "ItemsNext":
			c.page++
		case "ItemsPrev":
			c.page = max(0, c.page-1)
		default:
			group, clearSide := false, false
			switch {
			case strings.HasPrefix(payload, "Group"):
				group, payload = true, payload[5:]
			case strings.HasPrefix(payload, "Clear"):
				clearSide, payload = true, payload[5:]
			case strings.HasPrefix(payload, "Trade"):
				payload = payload[5:]
			default:
				return errors.New("unknown diplomacy control")
			}
			i, err := strconv.Atoi(payload)
			if err != nil {
				return err
			}
			if group {
				if i < 0 || i >= len(next.Choices) || next.Choices[i].Selected || next.Choices[i].Heading == "" {
					return errors.New("retired diplomacy group")
				}
				if c.folded == nil {
					c.folded = make(tradeFolds)
				}
				key := groupOf(next.Choices[i])
				c.folded[key] = !c.folded[key]
				c.page = 0
				return o.presentContact(p, &next)
			}
			if clearSide {
				err = c.runtime.ClearOffer(&next, i)
			} else {
				if i < 0 || i >= len(next.Choices) {
					return errors.New("retired diplomacy item")
				}
				choice := next.Choices[i]
				if choice.Gold && !choice.Selected && !choice.Denied {
					return o.editTradeGold(p, i, choice)
				}
				err = c.runtime.EditOffer(&next, i, 0)
			}
			if err != nil {
				return err
			}
			c.page, c.replies, c.folded = 0, 0, nil
		}
		return o.presentContact(p, &next)
	}
	i, e := strconv.Atoi(payload)
	if e != nil {
		return e
	}
	return o.replyContact(p, i)
}

func (o *worldOverlay) replyContact(p gamecore.Provider, i int) error {
	c := &o.contact
	c.page, c.replies, c.folded = 0, 0, nil
	next := *c.conversation
	e := c.runtime.ReplyConversation(&next, i)
	if e != nil {
		return e
	}
	if next.War {
		if e = session.DeclareDiplomacyWar(p, next.Request); e != nil {
			return e
		}
	}
	return o.presentContact(p, &next)
}

func (o *worldOverlay) editTradeGold(p gamecore.Provider, index int, choice session.TradeChoice) error {
	c := &o.contact
	dialog, owner := c.dialog, c.conversation
	if !owner.Trading || owner.CurrentDeals || owner.Closed {
		return errors.New("retired trade table")
	}
	err := session.OpenTradeGold(p, owner.Request, choice, func(amount int) error {

		if c.dialog != dialog || c.conversation != owner || c.runtime == nil {
			return nil
		}
		next := *owner
		if err := c.runtime.EditOffer(&next, index, amount); err != nil {
			return err
		}
		c.page, c.replies, c.folded = 0, 0, nil
		return o.presentContact(p, &next)
	})
	if err != nil {
		return err
	}
	return o.syncForms(p)
}
