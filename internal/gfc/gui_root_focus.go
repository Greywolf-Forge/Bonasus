package gfc

import (
	"errors"

	"bonasusx5/internal/processinput"
)

var (
	ErrGUIRootFocusAdapter = errors.New("GUIroot focus adapter is unavailable")
	ErrGUIRootCaptureEvent = errors.New("GUIroot capture event is not admitted")
)

type GUIRootFocusHost interface {
	Current(ActivityRef) (bool, error)
	MouseCaptureOwner(ActivityRef) (ActivityRef, bool, error)
	KeyCaptureOwner(ActivityRef) (ActivityRef, bool, error)
	ClearRootCaptureFlags(ActivityRef) error
	ReleaseRootMouseCapture(ActivityRef) error
	ReleaseRootKeyCapture(ActivityRef) error
	ClearInterfaceCapture() error
	MainScreenCheckboxMember(other ActivityRef, present bool) (bool, error)
	ProcessInputOwner() (*processinput.Owner, error)
}

type guiRootFocusRun struct {
	host GUIRootFocusHost
	self ActivityRef
}

func (r guiRootFocusRun) current() (bool, error) { return r.host.Current(r.self) }
func (r guiRootFocusRun) after(err error) (bool, error) {
	live, after := r.current()
	err = errors.Join(err, after)
	return live && err == nil, err
}

func (r guiRootFocusRun) ownsCapture() (bool, error) {
	ref, present, err := r.host.MouseCaptureOwner(r.self)
	if err != nil || present && ref == r.self {
		return present && ref == r.self, err
	}
	ref, present, err = r.host.KeyCaptureOwner(r.self)
	return present && ref == r.self, err
}

func (r guiRootFocusRun) releaseCapture() (bool, error) {
	if live, err := r.after(r.host.ClearRootCaptureFlags(r.self)); err != nil || !live {
		return false, err
	}
	if live, err := r.after(r.host.ReleaseRootMouseCapture(r.self)); err != nil || !live {
		return false, err
	}
	if live, err := r.after(r.host.ReleaseRootKeyCapture(r.self)); err != nil || !live {
		return false, err
	}
	return r.after(r.host.ClearInterfaceCapture())
}

func (r guiRootFocusRun) clearPressed() (bool, error) {
	owner, err := r.host.ProcessInputOwner()
	if err != nil {
		return false, err
	}
	if owner == nil {
		return false, ErrGUIRootFocusAdapter
	}
	owner.ClearPressed()
	return r.after(nil)
}

func ApplyGUIRootKeyFocus(host GUIRootFocusHost, self ActivityRef, gain bool, other ActivityRef, present bool, reason uint32) (completed bool, err error) {
	if host == nil {
		return false, ErrGUIRootFocusAdapter
	}
	r := guiRootFocusRun{host: host, self: self}
	if live, err := r.current(); err != nil || !live {
		return false, err
	}
	if gain {
		return true, nil
	}
	owns, err := r.ownsCapture()
	if err != nil {
		return false, err
	}
	if owns {
		if live, err := r.releaseCapture(); err != nil || !live {
			return false, err
		}
	}
	member, err := host.MainScreenCheckboxMember(other, present)
	if err != nil {
		return false, err
	}
	if member {
		return true, nil
	}
	return r.clearPressed()
}

type GUIRootCaptureKind uint8

const (
	GUIRootMouseCapture GUIRootCaptureKind = iota + 1
	GUIRootKeyCapture
)

type GUIRootCaptureMessage interface {
	ReadCapture() (GUIRootCaptureKind, uint32, error)
	DispatchBase(ActivityRef) (uint32, error)
}

type GUIRootDispatchResult struct {
	Value     uint32
	Completed bool
}

func ApplyGUIRootCaptureMessage(host GUIRootFocusHost, self ActivityRef, message GUIRootCaptureMessage) (result GUIRootDispatchResult, err error) {
	if host == nil || message == nil {
		return result, ErrGUIRootFocusAdapter
	}
	r := guiRootFocusRun{host: host, self: self}
	if live, err := r.current(); err != nil || !live {
		return result, err
	}
	kind, p0, err := message.ReadCapture()
	if err != nil {
		return result, err
	}
	if kind != GUIRootMouseCapture && kind != GUIRootKeyCapture {
		return result, ErrGUIRootCaptureEvent
	}
	if p0 == 0 {
		owns, err := r.ownsCapture()
		if err != nil {
			return result, err
		}
		if owns {
			if live, err := r.releaseCapture(); err != nil || !live {
				return result, err
			}
		}
		if live, err := r.clearPressed(); err != nil || !live {
			return result, err
		}
	}
	result.Value, err = message.DispatchBase(self)
	result.Completed, err = r.after(err)
	return result, err
}
