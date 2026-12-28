package gfc

import "errors"

var ErrControlSetFocusAdapter = errors.New("control set-focus adapter returned no owned value")

type ControlSetFocusResult struct {
	Accepted, Completed bool
}

type ControlFocusWindow interface {
	IsFocused() (bool, error)
	SetFocus() error
}

type ControlFocusWindowTransition interface {
	Finish() error
}

type ControlSetFocusHost interface {
	ControlFocusResolverHost
	ControlFocusHandoffHost
	HasFocusManager(ActivityRef) (bool, error)
	FocusWindow(ActivityRef) (ControlFocusWindow, error)
	BeginFocusWindowTransition(ActivityRef) (ControlFocusWindowTransition, error)
	NewSetFocusMessage(reason uint32) (ControlActivationMessage, error)
}

func RequestControlFocus(host ControlSetFocusHost, target ActivityRef, reason uint32) (result ControlSetFocusResult, err error) {
	if host == nil {
		return result, ErrControlSetFocusAdapter
	}
	r := controlActivationRun{host: host, self: target}
	live, err := r.current()
	if err != nil || !live {
		return result, err
	}
	message, err := host.NewSetFocusMessage(reason)
	if message == nil {
		if err == nil {
			err = ErrControlSetFocusAdapter
		}
		return result, err
	}
	defer r.finish(&result.Completed, &err, message.Release)
	if live, err = r.after(err); err != nil || !live {
		return result, err
	}
	raw, e := message.Send(target)
	result.Accepted = raw != 0
	result.Completed, err = r.after(e)
	return result, err
}

func ApplyControlSetFocus(host ControlSetFocusHost, self ActivityRef, reason uint32) (result ControlSetFocusResult, err error) {
	if reason != 0 && reason != 1 && reason != 8 && reason != 9 {
		return result, ErrControlFocusReason
	}
	if host == nil {
		return result, ErrControlSetFocusAdapter
	}
	r := controlActivationRun{host: host, self: self}
	live, err := r.current()
	if err != nil || !live {
		return result, err
	}
	attached, err := host.HasFocusManager(self)
	if err != nil {
		return result, err
	}
	if !attached {
		return ControlSetFocusResult{Completed: true}, nil
	}
	resolved, err := ResolveControlFocus(host, self, reason, false, true)
	if err != nil || !resolved.Completed {
		return result, err
	}
	if resolved.Present && resolved.Target != self {
		result, err = RequestControlFocus(host, resolved.Target, reason)

		if live, e := r.after(err); e != nil || !live {
			result.Completed = false
			err = e
		}
		return result, err
	}

	owner, present, err := host.KeyboardOwner(self)
	if live, err = r.after(err); err != nil || !live {
		return result, err
	}
	if present && owner == self {
		return ControlSetFocusResult{Accepted: true, Completed: true}, nil
	}
	window, err := host.FocusWindow(self)
	if live, err = r.after(err); err != nil || !live {
		return result, err
	}
	if window != nil {
		focused, e := window.IsFocused()
		if live, err = r.after(e); err != nil || !live {
			return result, err
		}
		if !focused {
			live, err = focusSetWindow(r, host, window)
			if err != nil || !live {
				return result, err
			}
		}
	}

	done, err := ApplyControlFocusHandoff(host, self, reason)
	return ControlSetFocusResult{Accepted: done, Completed: done}, err
}

func focusSetWindow(r controlActivationRun, host ControlSetFocusHost, window ControlFocusWindow) (completed bool, err error) {
	transition, err := host.BeginFocusWindowTransition(r.self)
	if transition == nil {
		if err == nil {
			err = ErrControlSetFocusAdapter
		}
		return false, err
	}

	defer r.finish(&completed, &err, transition.Finish)
	if live, e := r.after(err); e != nil || !live {
		return false, e
	}
	err = window.SetFocus()
	return err == nil, err
}
