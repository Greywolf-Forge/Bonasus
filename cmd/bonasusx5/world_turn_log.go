//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"errors"
	"fmt"
	"slices"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/session"
)

type worldTurnLog struct {
	control  session.TurnLog
	revision uint64
	id       uint64
	view     *session.LogView
	refresh  bool
	target   int
}

func (l *worldTurnLog) publish(o *gfc.Owner, v *session.LogView, chat bool) (err error) {
	if err = o.Begin(); err != nil {
		return err
	}
	id := l.id
	defer func() {
		err = errors.Join(err, o.Finish(err == nil))
		if err == nil {
			l.id, l.view, l.target, l.refresh = id, v, v.Target, false
		}
	}()
	call := func(method string, args ...any) error { _, e := o.Invoke(id, method, args); return e }
	fresh := id == 0
	if fresh {
		id, err = o.Invoke(0, "create", []any{"", true, false})
		if err != nil {
			return err
		}
		if err = o.PlaceAboveInterface(id); err != nil {
			return err
		}
		if err = o.RestoreTabWindow(id, l.control.InitialBounds(o.ClientSize())); err != nil {
			return err
		}
	}
	for i, page := range v.Pages {
		name := fmt.Sprintf("LogPage%d", i)
		if fresh {
			if err = call("attachTabItem", name, page.Label); err != nil {
				return err
			}
		}
		rows := make([]string, len(page.Rows))
		for j, row := range page.Rows {
			rows[j] = row.Text
		}
		var pick gfc.Callback
		if i == session.LogEvents {
			pick = gfc.Callback{Module: "TurnLog", Function: "FxsTurnLogEventSelect"}
		}
		if err = o.SetTabList(id, name, name+"Rows", rows, pick); err != nil {
			return err
		}
		if i != session.LogChat {
			continue
		}
		labels := make([]string, len(v.Recipients))
		var selected int32
		for j, r := range v.Recipients {
			labels[j] = r.Label
			if r.ID == v.Target {
				selected = int32(j)
			}
		}
		if fresh {
			if err = call("attachHBox", name, "ChatControls"); err != nil {
				return err
			}
			if err = call("attachDropDown", "ChatControls", "Recipients", "", labels, "TurnLog", "FxsTurnLogChatTargetChange", "", selected); err != nil {
				return err
			}
			if err = call("attachEdit", "ChatControls", "Message", "", "TurnLog", "FxsTurnLogChatMessageSend", ""); err != nil {
				return err
			}
			if err = call("setLayoutFlag", "Message", "LAYOUT_SIZE_HEXPANDING"); err != nil {
				return err
			}
		} else if err = o.ReplaceTabChoices(id, "Recipients", labels, selected); err != nil {
			return err
		}
	}
	if chat {
		if err = call("setActiveTab", int32(session.LogChat)); err != nil {
			return err
		}
	}
	return call("enable", true)
}

func (l *worldTurnLog) sync(p gamecore.Provider, o *gfc.Owner) error {
	revision := l.control.PresentationRevision()
	if revision != l.revision && l.id != 0 {
		if e := o.Begin(); e != nil {
			return e
		}
		_, e := o.Invoke(l.id, "destroy", nil)
		if err := errors.Join(e, o.Finish(e == nil)); err != nil {
			return err
		}
		l.id, l.view, l.target, l.refresh = 0, nil, session.LogEveryone, false
	}
	l.revision = revision
	want := l.control.Visible() && !o.Snapshot().BlocksWorldInput()
	if l.id == 0 && !want {
		return nil
	}
	visible := l.id != 0 && o.Snapshot().DialogVisible(l.id)
	if !want {
		if !visible {
			return nil
		}
		if e := o.Begin(); e != nil {
			return e
		}
		_, e := o.Invoke(l.id, "enable", []any{false})
		return errors.Join(e, o.Finish(e == nil))
	}
	if dirty := l.control.TakeDirty(); l.view == nil || slices.Contains(dirty, l.view.Player) {
		l.refresh = true
	}
	request, show := l.control.TakeShowRequest()
	if !show && !l.refresh && visible {
		return nil
	}
	target := l.target
	if l.view == nil {
		target = session.LogEveryone
	}
	chat := show && request != -1
	if chat {
		target = request
	}
	v, e := session.ReadLogView(p, target)
	if e != nil || v == nil {
		return e
	}
	return l.publish(o, v, chat)
}

func (l *worldTurnLog) input(p gamecore.Provider, o *gfc.Owner, event gfc.Input) error {
	if !l.control.Visible() || o.Snapshot().BlocksWorldInput() {
		return nil
	}
	if e := o.Begin(); e != nil {
		return e
	}
	action, e := o.AcceptInput(event)
	finish := o.Finish(e == nil)
	if onlyErrorCause(e, gfc.ErrRetiredScreenInput) {
		return finish
	}
	if err := errors.Join(e, finish); err != nil {
		return err
	}
	switch action.Kind {
	case "WindowClose":
		l.control.Close()
		return nil
	case "WindowPlace":
		bounds, err := o.TabWindowBounds(l.id)
		if err == nil {
			l.control.SetBounds(bounds)
		}
		return err
	case "DropDown":
		index := int(action.Value)
		if index < 0 || index >= len(l.view.Recipients) {
			return errors.New("invalid log recipient")
		}
		l.target, l.refresh = l.view.Recipients[index].ID, true
	case "ListBox":
		if action.Callback.Function == "" {
			return nil
		}
		current, err := l.view.FocusEvent(p, int(action.Value))
		if err != nil {
			return err
		}
		if !current {
			l.refresh = true
		}
	}
	return l.sync(p, o)
}
