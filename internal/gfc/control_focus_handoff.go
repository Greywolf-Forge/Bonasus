package gfc

import "errors"

var ErrControlFocusAdapter = errors.New("control focus adapter returned no owned value")

type ControlFocusOwner interface {
	Reference() (ActivityRef, bool)
	Release() error
}

type ControlFocusHandoffHost interface {
	ControlActivationHost
	CaptureKeyboardOwner(self ActivityRef) (ControlFocusOwner, error)
	ReplaceKeyboardOwner(self, newOwner ActivityRef, present bool) error
	NewKeyFocusMessage(gain bool, other ActivityRef, present bool, reason uint32) (ControlActivationMessage, error)
}

func ApplyControlFocusHandoff(host ControlFocusHandoffHost, self ActivityRef, reason uint32) (completed bool, err error) {
	if host == nil {
		return false, ErrControlFocusAdapter
	}
	r := controlActivationRun{host: host, self: self}
	live, err := r.current()
	if err != nil || !live {
		return false, err
	}
	value, err := host.CaptureKeyboardOwner(self)
	if value == nil {
		if err == nil {
			err = ErrControlFocusAdapter
		}
		return false, err
	}
	old := focusOwnedLocal{value: value, held: true}
	defer r.finish(&completed, &err, old.release)
	if live, err = r.after(err); err != nil || !live {
		return false, err
	}
	ref, present := value.Reference()
	if live, err = focusLossAndInstall(r, host, ref, present, reason); err != nil || !live {
		return false, err
	}
	if live, err = focusGainAndRelease(r, host, &old, ref, present, reason); err != nil || !live {
		return false, err
	}

	return r.sendNew(self, ControlActivationCommand, true)
}

type focusOwnedLocal struct {
	value ControlFocusOwner
	held  bool
}

func (o *focusOwnedLocal) release() error {
	if !o.held {
		return nil
	}
	o.held = false
	return o.value.Release()
}

func focusLossAndInstall(r controlActivationRun, host ControlFocusHandoffHost, old ActivityRef, present bool, reason uint32) (completed bool, err error) {
	live, err := r.current()
	if err != nil || !live {
		return false, err
	}
	if present {
		loss, e := host.NewKeyFocusMessage(false, r.self, true, reason)
		err = e
		if loss == nil {
			if err == nil {
				err = ErrControlFocusAdapter
			}
			return false, err
		}
		defer r.finish(&completed, &err, loss.Release)
		if live, err = r.after(err); err != nil || !live {
			return false, err
		}
		if live, err = r.after(host.ReplaceKeyboardOwner(r.self, ActivityRef{}, false)); err != nil || !live {
			return false, err
		}
		if live, err = r.sendMessage(loss, old); err != nil || !live {
			return false, err
		}
	}

	return r.after(host.ReplaceKeyboardOwner(r.self, r.self, true))
}

func focusGainAndRelease(r controlActivationRun, host ControlFocusHandoffHost, old *focusOwnedLocal, ref ActivityRef, present bool, reason uint32) (completed bool, err error) {
	live, err := r.current()
	if err != nil || !live {
		return false, err
	}
	gain, err := host.NewKeyFocusMessage(true, ref, present, reason)
	if gain == nil {
		if err == nil {
			err = ErrControlFocusAdapter
		}
		return false, err
	}

	defer r.finish(&completed, &err, gain.Release)
	defer r.finish(&completed, &err, old.release)
	if live, err = r.after(err); err != nil || !live {
		return false, err
	}
	return r.sendMessage(gain, r.self)
}
