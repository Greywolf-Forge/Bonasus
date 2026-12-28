//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "turn_log_player.h"
#include "players.h"
#include "cursor.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/presentation"
)

const (
	LogEvents = iota
	LogChat
	LogCombat
	LogQuests
	logPages
)
const (
	LogEveryone = -2
	LogTeam     = -3
)

type LogRow struct {
	Text  string
	Index int
	X, Y  int
}
type LogRecipient struct {
	ID    int
	Label string
}
type LogPage struct {
	Label string
	Rows  []LogRow
}
type LogView struct {
	history        []TurnLogEntry
	team           int
	Player, Target int
	Pages          [logPages]LogPage
	Recipients     []LogRecipient
}

type logReader struct {
	p                   gamecore.Provider
	player, team, slots int
	texts               *gametext.Catalog
}

func (r logReader) identity(id int) (C.x5_log_player, error) {
	var v C.x5_log_player
	var f C.x5_failure
	if id < 0 || id >= r.slots {
		return v, fmt.Errorf("invalid Turn Log player %d", id)
	}
	if C.x5_log_player_v1(r.p.Handle, r.p.Base, C.int32_t(id), &v, &f) == 0 {
		return v, errors.New(C.GoString(&f.text[0]))
	}
	return v, Check(r.p)
}
func (r logReader) name(id int, key bool) (string, error) {
	var ptr *C.x5_wide
	var n C.size_t
	var f C.x5_failure
	if C.x5_log_name_v1(r.p.Handle, r.p.Base, C.int32_t(id), truth(key), &ptr, &n, &f) == 0 {
		return "", errors.New(C.GoString(&f.text[0]))
	}
	text, e := wideText(ptr, n)
	return text, errors.Join(e, Check(r.p))
}

func (r logReader) recipients(civ int) ([]LogRecipient, error) {
	all, e := r.texts.Plain("TXT_KEY_MISC_SAY_TO_ALL")
	if e != nil {
		return nil, e
	}
	out := []LogRecipient{{LogEveryone, all}}
	var count C.int32_t
	var f C.x5_failure
	if C.x5_log_members_v1(r.p.Handle, r.p.Base, C.int32_t(r.team), &count, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	if e = Check(r.p); e != nil {
		return nil, e
	}
	if count > 1 {
		label, e := r.texts.Plain("TXT_KEY_MISC_SAY_TO_TEAM")
		if e != nil {
			return nil, e
		}
		out = append(out, LogRecipient{LogTeam, label})
	}
	for i := range civ {
		if i == r.player {
			continue
		}
		person, e := r.identity(i)
		if e != nil {
			return nil, e
		}
		if person.alive == 0 || person.human == 0 {
			continue
		}
		name, e := r.name(i, true)
		if e != nil {
			return nil, e
		}
		label, e := r.texts.Format("TXT_KEY_MISC_SAY_TO_PLAYER", []gametext.Argument{{Text: name, IsText: true}})
		if e != nil {
			return nil, e
		}
		out = append(out, LogRecipient{i, label})
	}
	return out, nil
}

func logColor(text string, color [4]float32) (string, error) {
	var value [4]int
	for i, x := range color {
		if !(x >= 0 && x <= 1) {
			return "", errors.New("invalid Turn Log color component")
		}
		value[i] = int(float64(x) * 255)
	}
	return fmt.Sprintf("<color=%d,%d,%d,%d>%s</color>", value[0], value[1], value[2], value[3], text), nil
}

func matchesChat(m TurnLogEntry, local, target int, sameTeam bool) bool {
	switch target {
	case LogEveryone:
		return m.Target == LogEveryone
	case LogTeam:
		return m.Target == LogTeam && sameTeam
	}
	if m.Sender == local {
		return m.Target == target
	}
	return m.Target == local && m.Sender == target
}

func (r logReader) sender(id int) (string, error) {
	label, e := r.name(id, false)
	if e != nil {
		return "", e
	}
	color, e := primaryPlayerColor(r.p, int32(id))
	if e != nil {
		return "", e
	}
	return logColor(label+">", color)
}

func (r logReader) appendHistory(view *LogView, history []TurnLogEntry) error {
	dates := map[int]string{}
	senders := map[int]string{}
	for i := len(history) - 1; i >= 0; i-- {
		m := history[i]
		page := LogEvents
		row := LogRow{Text: m.Text, Index: i, X: m.X, Y: m.Y}
		var e error
		switch m.Type {
		case 4:
			page = LogChat
			if len(view.Pages[page].Rows) >= 50 {
				continue
			}
			person, e := r.identity(m.Sender)
			if e != nil {
				return e
			}
			if !matchesChat(m, r.player, view.Target, int(person.team) == r.team) {
				continue
			}
			prefix, ok := senders[m.Sender]
			if !ok {
				prefix, e = r.sender(m.Sender)
				if e != nil {
					return e
				}
				senders[m.Sender] = prefix
			}
			row.Text = prefix + " " + m.Text
		case 5:
			page = LogCombat
		default:
			if m.Type == 6 {
				page = LogQuests
			}
			date, ok := dates[m.Turn]
			if !ok {
				if m.Turn < math.MinInt32 || m.Turn > math.MaxInt32 {
					return errors.New("invalid Turn Log date")
				}
				date, e = turnDate(r.p, int32(m.Turn), false)
				if e != nil {
					return e
				}
				dates[m.Turn] = date
			}
			row.Text = date + ": " + m.Text
			if page == LogEvents && m.Color >= 0 {
				color, e := InfoColor(r.p, int32(m.Color))
				if e != nil {
					return e
				}
				row.Text, e = logColor(row.Text, color)
				if e != nil {
					return e
				}
			}
		}
		view.Pages[page].Rows = append(view.Pages[page].Rows, row)
	}
	return nil
}

func ReadLogView(p gamecore.Provider, target int) (*LogView, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	active, e := readDealPlayer(p, nil)
	if e != nil || active < 0 {
		return nil, e
	}
	var humans, over, between C.int
	var f C.x5_failure
	if C.x5_cursor_turn_v1(p.Handle, p.Base, &humans, &over, &between, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	if e = Check(p); e != nil || humans <= 0 {
		return nil, e
	}
	var slots C.x5_roster
	if C.x5_roster_slots_v1(p.Handle, p.Base, &slots, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	if e = Check(p); e != nil {
		return nil, e
	}
	r := logReader{p: p, player: int(active), slots: int(slots.players), texts: h.translations}
	if r.texts == nil {
		return nil, errors.New("Turn Log requires the active text catalog")
	}
	me, e := r.identity(r.player)
	if e != nil {
		return nil, e
	}
	r.team = int(me.team)
	view := &LogView{Player: r.player, Target: LogEveryone}
	for i, key := range [...]string{"TXT_KEY_EVENT_LOG", "TXT_KEY_CHAT_LOG", "TXT_KEY_COMBAT_MESSAGE_LOG", "TXT_KEY_QUEST_MESSAGE_LOG"} {
		view.Pages[i].Label, e = r.texts.Plain(key)
		if e != nil {
			return nil, e
		}
	}
	view.Recipients, e = r.recipients(int(slots.civ_players))
	if e != nil {
		return nil, e
	}
	for _, v := range view.Recipients {
		if v.ID == target {
			view.Target = target
			break
		}
	}
	entries, e := readLogEntries(p, r.player)
	if e != nil {
		return nil, e
	}
	view.history, view.team = entries, r.team
	if e = r.appendHistory(view, entries); e != nil {
		return nil, e
	}
	return view, nil
}

func (v *LogView) FocusEvent(p gamecore.Provider, index int) (bool, error) {
	if v == nil || index < 0 || index >= len(v.Pages[LogEvents].Rows) {
		return false, errors.New("invalid Events row")
	}
	now, e := ReadLogView(p, v.Target)
	if e != nil || now == nil || now.Player != v.Player || now.team != v.team || !slices.Equal(now.history, v.history) {
		return false, e
	}
	event := now.Pages[LogEvents].Rows[index]
	if event.X < 0 || event.Y < 0 {
		return true, nil
	}
	var point C.x5_log_point
	var f C.x5_failure
	if C.x5_log_point_v1(p.Handle, p.Base, C.int(event.X), C.int(event.Y), C.int(v.team), &point, &f) == 0 {
		return false, errors.New(C.GoString(&f.text[0]))
	}
	if e = Check(p); e != nil || point.revealed == 0 {
		return true, e
	}
	x5_camera_target(C.uintptr_t(activeClient.Load().token), 1, C.int(presentation.CameraLookNormal), 0, point.x, point.y, point.px, point.py, point.pz, point.scale, point.travel)
	return true, Check(p)
}
