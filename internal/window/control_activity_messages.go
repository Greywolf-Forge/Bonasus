//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"errors"
)

const (
	doActivateName = "GFC_Control_Message_DoActivate"
	onActivateName = "GFC_Control_Message_OnActivate"
	doSetFocusName = "GFC_Control_Message_DoSetFocus"
	onKeyFocusName = "GFC_Control_Message_OnKeyFocus"
)

type activityMessage struct {
	a       *windowActivity
	message gfc.ControlPendingLocalMessage
	other   *activityControl
}

func (a *windowActivity) makeMessage(name string, p0 uint32) (*activityMessage, error) {
	id, err := a.window.nativeMessages.event(name)
	if err != nil {
		return nil, err
	}
	return &activityMessage{a: a, message: gfc.ControlPendingLocalMessage{Event: id, P: [6]uint32{p0}}}, nil
}
func activityBOOL(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}
func (a *windowActivity) NewActivationMessage(kind gfc.ControlActivationMessageKind, on bool) (gfc.ControlActivationMessage, error) {
	name := doActivateName
	switch kind {
	case gfc.ControlActivationNotification:
		name = onActivateName
	case gfc.ControlActivationCommand:
	default:
		return nil, errActivityProfile
	}
	m, e := a.makeMessage(name, activityBOOL(on))
	if e != nil {
		return nil, e
	}
	return m, nil
}
func (a *windowActivity) NewSetFocusMessage(reason uint32) (gfc.ControlActivationMessage, error) {
	m, e := a.makeMessage(doSetFocusName, reason)
	if e != nil {
		return nil, e
	}
	return m, nil
}
func (a *windowActivity) NewKeyFocusMessage(gain bool, other activityRef, present bool, reason uint32) (gfc.ControlActivationMessage, error) {
	m, e := a.makeMessage(onKeyFocusName, activityBOOL(gain))
	if e != nil {
		return nil, e
	}
	m.message.Flags = 0x20
	m.message.P[2] = reason
	if present {
		n, e := a.lookup(other)
		if e != nil {
			return nil, e
		}
		if e = n.receiver.Retain(); e != nil {
			return nil, e
		}
		m.other = n
	}
	return m, nil
}
func (m *activityMessage) Send(ref activityRef) (uint32, error) {
	if m.a == nil {
		return 0, errNativeMessageRelease
	}
	n, e := m.a.lookup(ref)
	if e != nil {
		return 0, e
	}
	old := m.a.message
	m.a.message = m
	defer func() { m.a.message = old }()
	return n.receiver.SendControlMessage(&m.message)
}
func (m *activityMessage) Release() error {
	if m.a == nil {
		return errNativeMessageRelease
	}
	m.a = nil
	if m.other != nil {
		n := m.other
		m.other = nil
		return n.receiver.Release()
	}
	return nil
}
func (r *nativeControlReceiver) typedKeyFocus(message *gfc.ControlPendingLocalMessage) bool {
	n, ok := r.owner.(*activityControl)
	if !ok || len(r.maps) != 0 || message.Flags != 0x20 || message.P[1] != 0 {
		return false
	}
	m := n.host.message
	if m == nil || &m.message != message || m.a != n.host {
		return false
	}
	event, e := r.runtime.event(onKeyFocusName)
	return e == nil && message.Event == event && (m.other == nil || m.other.holds > 0 && m.other.host == n.host)
}
func (n *activityControl) receive(message *gfc.ControlPendingLocalMessage) (uint32, error) {
	a := n.host
	m := a.message
	if m == nil || &m.message != message || len(n.receiver.maps) != 0 {
		return 0, errActivityProfile
	}
	for _, name := range []string{doSetFocusName, onKeyFocusName, doActivateName, onActivateName} {
		event, e := n.receiver.runtime.event(name)
		if e != nil {
			return 0, e
		}
		if event != message.Event {
			continue
		}
		p := message.P
		switch name {
		case doSetFocusName:
			result, e := gfc.ApplyControlSetFocus(a, n.ref, p[0])
			if !result.Completed && e == nil {
				e = errDialogTreeRetired
			}
			return activityBOOL(result.Accepted), e
		case doActivateName:
			done, e := gfc.ApplyControlActivation(a, n.ref, p[0] != 0)
			if !done && e == nil {
				e = errDialogTreeRetired
			}
			return activityBOOL(done), e
		case onKeyFocusName:
			if !n.receiver.typedKeyFocus(message) {
				return 0, errNativeMessagePayload
			}
			if n.ref.Screen == 0 {
				var other activityRef
				if m.other != nil {
					other = m.other.ref
				}
				done, e := gfc.ApplyGUIRootKeyFocus(a, n.ref, p[0] != 0, other, m.other != nil, p[2])
				if !done && e == nil {
					e = errDialogTreeRetired
				}
				return 0, e
			}

			return 0, nil
		case onActivateName:
			return 0, nil
		}
	}
	return 0, errActivityProfile
}

type activityFocusHold struct{ n *activityControl }

func (h *activityFocusHold) Reference() (activityRef, bool) {
	if h.n == nil {
		return activityRef{}, false
	}
	return h.n.ref, true
}
func (h *activityFocusHold) Release() error {
	n := h.n
	h.n = nil
	if n == nil {
		return nil
	}
	return n.receiver.Release()
}
func (a *windowActivity) CaptureKeyboardOwner(self activityRef) (gfc.ControlFocusOwner, error) {
	if _, e := a.lookup(self); e != nil {
		return nil, e
	}
	if a.keyboard != nil {
		if e := a.keyboard.receiver.Retain(); e != nil {
			return nil, e
		}
	}
	return &activityFocusHold{a.keyboard}, nil
}
func (a *windowActivity) ReplaceKeyboardOwner(self, newOwner activityRef, present bool) error {
	if _, e := a.lookup(self); e != nil {
		return e
	}
	var next *activityControl
	if present {
		n, e := a.lookup(newOwner)
		if e != nil {
			return e
		}
		if e = n.receiver.Retain(); e != nil {
			return e
		}
		next = n
	}
	if a.keyboard != nil {
		if e := a.keyboard.receiver.Release(); e != nil {
			a.keyboard = nil
			if next != nil {
				e = errors.Join(e, next.receiver.Release())
			}
			return e
		}
	}
	a.keyboard = next
	return nil
}
