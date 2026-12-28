//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"sync/atomic"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
)

type playInterfaceReport struct {
	FormsOpened         uint64         `json:",omitempty"`
	NativeReply         *gfc.FormInput `json:",omitempty"`
	Opened              *session.PendingPopup
	Actions             uint64
	Last                *gfc.ScreenEvent `json:",omitempty"`
	SoundSelectionReady *bool            `json:",omitempty"`
}

type worldOverlay struct {
	overlayCycle
	observeActions bool
	controls       gfc.Owner
	inbox          *gfc.Inbox
	clock          *gfc.ScreenClock
}

type overlayCycle struct {
	contact     worldContact
	log         worldTurnLog
	messages    session.HUDLines
	messageText atomic.Pointer[string]
	status      atomic.Pointer[window.HUDStatus]
	state       atomic.Pointer[playInterfaceReport]
}

func (o *worldOverlay) publishHUDStatus(p gamecore.Provider) error {
	v, err := session.ReadHUDStatus(p)
	if err != nil {
		return err
	}
	if v.Timer == "" && v.Center == "" {
		o.status.Store(nil)
		return nil
	}
	prior := o.status.Load()
	if prior != nil && prior.Timer == v.Timer && prior.Center == v.Center {
		return nil
	}
	bank, err := session.WorldGameFont(p)
	if err != nil {
		return err
	}
	o.status.Store(&window.HUDStatus{Timer: v.Timer, Center: v.Center, Font: bank})
	return nil
}

func (o *worldOverlay) beginCycle() {
	o.overlayCycle = overlayCycle{}
	o.inbox, o.clock = gfc.NewInbox(), gfc.NewScreenClock()
}

func (o *worldOverlay) start(p gamecore.Provider) error {
	o.state.Store(&playInterfaceReport{})
	return o.pump(p)
}
func (o *worldOverlay) openMenu(p gamecore.Provider) error {
	if o == nil {
		return errors.New("ordinary game menu requires a presented interface")
	}
	if o.blocksWorld() {
		return nil
	}
	forms, e := session.OpenGameMenu(p)
	if e != nil {
		return e
	}
	return o.publishForms(forms)
}
func (o *worldOverlay) publishForms(forms []gfc.PopupForm) error {
	before := len(o.controls.Snapshot().Forms())
	if err := o.controls.ReplaceForms(forms); err != nil {
		return err
	}
	if current := o.state.Load(); current != nil && len(forms) > before {
		v := *current
		v.FormsOpened++
		o.state.Store(&v)
	}
	return nil
}

func (o *worldOverlay) syncForms(p gamecore.Provider) error {
	live, e := session.PresentedForms(p)
	if e != nil {
		return e
	}
	old := o.controls.Snapshot().SDKForms()
	if !slices.EqualFunc(live, old, func(a, b gfc.PopupForm) bool { return a.Serial == b.Serial && a.Minimized == b.Minimized }) {
		if e = o.publishForms(live); e != nil {
			return e
		}
	}
	return nil
}

func (o *worldOverlay) replyForm(p gamecore.Provider, event gfc.Input) (*gfc.FormInput, error) {
	input, err := o.controls.FormInput(event)
	if onlyErrorCause(err, gfc.ErrRetiredScreenInput) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if m := event.Pointer; m.Present {
		restore, e := session.UsePointerModifiers(p, m.Alt, m.Ctrl, m.Shift)
		if e != nil {
			return nil, e
		}
		if restore != nil {
			defer restore()
		}
	}
	forms, err := session.ReplyForm(p, input)
	if onlyErrorCause(err, gfc.ErrRetiredScreenInput) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := o.controls.ReplaceForms(forms); err != nil {
		return nil, err
	}
	return &input, nil
}

func (o *worldOverlay) pump(p gamecore.Provider) error {

	if e := session.AdvanceFormPresentation(p); e != nil {
		return e
	}
	if e := o.syncForms(p); e != nil {
		return e
	}
	if c := &o.contact; c.dialog != 0 && c.conversation != nil {
		closed := c.screen.TakeCloseRequest()
		if closed || c.refresh {
			c.refresh = false
			next := *c.conversation
			if closed {
				next.Closed = true
			} else if err := c.runtime.RefreshConversation(&next); err != nil {
				return err
			}
			if err := o.presentContact(p, &next); err != nil {
				return err
			}
		}
	}
	if o.controls.Snapshot().BlocksWorldInput() {
		return o.log.sync(p, &o.controls)
	}

	if e := o.openContact(p); e != nil {
		return e
	}
	if o.contact.dialog != 0 {
		return o.log.sync(p, &o.controls)
	}
	q, e := session.OpenNextScreen(p)
	current := *o.state.Load()
	if errors.Is(e, session.ErrNativePopup) {
		forms, err := session.OpenNextForm(p)
		if err != nil {
			return err
		}
		if err = o.publishForms(forms); err != nil {
			return err
		}
		current = *o.state.Load()
	} else if e != nil {
		return e
	} else if q != nil {
		current.Opened = q
	} else {
		return o.log.sync(p, &o.controls)
	}
	current.SoundSelectionReady, e = session.SoundSelectionState(p)
	if e != nil {
		return e
	}
	o.state.Store(&current)

	return o.log.sync(p, &o.controls)
}
func (o *worldOverlay) dispatch(rt *script.Runtime, p gamecore.Provider, event gfc.Input) error {
	if gfcInputTraceEnabled {
		observeGFCInput("dispatch-enter", event, map[string]any{})
	}
	if o.contact.dialog != 0 && event.Dialog == o.contact.dialog && !event.IsForm() {
		return o.respondContact(p, event)
	}
	if o.log.id != 0 && event.Dialog == o.log.id && !event.IsForm() {
		return o.log.input(p, &o.controls, event)
	}
	if taken, e := rt.ResolutionInput(event); e != nil {
		if gfcInputTraceEnabled {
			observeGFCInput("resolution-error", event, map[string]any{"Error": e.Error()})
		}
		return e
	} else if taken {
		if gfcInputTraceEnabled {
			observeGFCInput("resolution-consumed", event, map[string]any{})
		}
		return nil
	}

	menu, e := session.CurrentFlyout(p)
	if e != nil {
		return e
	}
	if menu != nil {
		if _, e = session.ReplyFlyout(p, gfc.FlyoutReply{Serial: menu.Serial, Dismiss: true}); e != nil {
			return e
		}
	}
	current := *o.state.Load()
	var err error
	if event.IsForm() {
		input, e := o.replyForm(p, event)
		if e != nil {
			return e
		}
		if input == nil {
			return nil
		}
		current.NativeReply = input
	} else {
		a, e := rt.Dispatch(event)
		if gfcInputTraceEnabled {
			fields := map[string]any{"Kind": a.Kind, "ScreenPresent": a.Screen != nil, "Error": fmt.Sprint(e)}
			if a.Screen != nil {
				fields["ScreenID"], fields["Name"], fields["Action"] = a.Screen.ID, a.Screen.Name, a.Screen.Action
			}
			observeGFCInput("dispatch-result", event, fields)
		}
		if onlyErrorCause(e, gfc.ErrRetiredScreenInput) {
			return nil
		}
		if e != nil {
			return fmt.Errorf("dispatch interface input: %w", e)
		}
		if gesture := event.Minimap; gesture != nil {
			if o.observeActions {
				target, err := session.CurrentCamera(p)
				if err != nil {
					return err
				}
				fmt.Fprintf(os.Stderr, "Dispatched minimap drag=%t local=%v camera=%+v\n", gesture.Drag, gesture.Local, target)
			}
		} else if a.Screen == nil {
			return nil
		} else {
			current.Last = a.Screen
		}
		if o.observeActions && a.Screen != nil {
			if a.Kind == "MovieDone" {
				cause := "EOF"
				if event.MovieCause == gfc.MovieOnUp {
					cause = "OnUp"
				}
				fmt.Fprintf(os.Stderr, "Dispatched GFC movie S%d notify=19 cause=%s\n", a.Screen.ID, cause)
			} else {
				fmt.Fprintf(os.Stderr, "Dispatched GFC S%d %s %d\n", a.Screen.ID, a.Screen.Name, a.Screen.Action.Type)
			}
		}
	}
	current.Actions++
	current.SoundSelectionReady, err = session.SoundSelectionState(p)
	if err != nil {
		return err
	}
	o.state.Store(&current)
	if err = o.pump(p); err != nil {
		return err
	}
	return nil
}
func (o *worldOverlay) blocksWorld() bool {
	return o != nil && o.controls.Snapshot().BlocksWorldInput()
}

func (o *worldOverlay) report(frame *gfc.Frame) *playInterfaceReport {
	v := o.state.Load()
	if v == nil || v.Last == nil || !v.Last.CloseRequested {
		return v
	}
	event := v.Last.ObserveClose(frame)
	copy := *v
	copy.Last = &event
	return &copy
}

func (o *worldOverlay) blocksInput(key bool) bool {
	if key {
		return o != nil && o.controls.Snapshot().BlocksScreenKeys()
	}
	return o.blocksWorld()
}
