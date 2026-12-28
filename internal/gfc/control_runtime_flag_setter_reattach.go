package gfc

import "errors"

func (r controlRuntimeFlagSetterRun) reattach(requested, next ControlFlagWords) (invoked, completed bool, err error) {
	parent, callErr := r.host.FocusParentControl(r.self)
	live, err := r.after(r.self, callErr)
	if err != nil || !live {
		return false, false, err
	}
	if !parent.Present {
		return false, true, nil
	}
	live, err = r.after(parent.Ref, nil)
	if err != nil || !live {
		return false, false, err
	}
	hold, callErr := r.host.RetainLayoutControl(r.self)
	if hold != nil {
		defer func() {

			err = errors.Join(err, hold.ReleaseLayoutControl())
			live, after := r.after(parent.Ref, nil)
			err = errors.Join(err, after)
			completed = completed && live && err == nil
		}()
	}
	live, err = r.after(parent.Ref, callErr)
	if err != nil || !live {
		return false, false, err
	}
	if hold == nil {
		return false, false, errControlRuntimeFlagSetter
	}

	property, err := r.host.OwnContextProperty(parent.Ref)
	if err != nil {
		return false, false, err
	}
	calls, ok := property.(controlRuntimeReattachProperty)
	if !ok {
		return false, false, errControlRuntimeFlagSetter
	}
	executed, callErr := calls.RuntimeDetachControl44(r.self)
	if !executed {
		live, after := r.after(parent.Ref, errors.Join(callErr, errControlRuntimeFlagSetter))
		return false, live, after
	}
	invoked = true

	r.publishReattach(requested, next)
	attached, attachErr := calls.RuntimeAttachControl3C(r.self)
	err = errors.Join(callErr, attachErr)
	live, after := r.after(parent.Ref, nil)
	err = errors.Join(err, after)
	completed = attached && live && err == nil
	return invoked, completed, err
}

func (r controlRuntimeFlagSetterRun) parentBit4(next uint32) (bool, error) {
	parent, callErr := r.host.FocusParentControl(r.self)
	live, err := r.after(r.self, callErr)
	if err != nil || !live {
		return false, err
	}
	if !parent.Present {
		return true, nil
	}
	live, err = r.after(parent.Ref, nil)
	if err != nil || !live {
		return false, err
	}
	property, err := r.host.OwnContextProperty(parent.Ref)
	if err != nil {
		return false, err
	}
	calls, ok := property.(controlRuntimeFlagParentProperty)
	if !ok {
		return false, errControlRuntimeFlagSetter
	}
	completed, callErr := calls.RuntimeControlFlag4Changed84(next&4 != 0, r.self)
	live, err = r.after(parent.Ref, callErr)
	return completed && live && err == nil, err
}

func (r controlRuntimeFlagSetterRun) containerTokens() (bool, error) {
	property, err := r.host.RuntimeContainerProperty(r.self)
	if err != nil {
		return false, err
	}
	if property == nil {
		return true, nil
	}
	isControl, callErr := property.IsContextControl()
	live, err := r.after(r.self, callErr)
	if err != nil || !live {
		return false, err
	}
	if !isControl {
		return true, nil
	}
	fresh, err := r.host.RuntimeContainerProperty(r.self)
	if err != nil {
		return false, err
	}
	if fresh == nil {
		return false, errControlRuntimeFlagSetter
	}
	owner, err := fresh.ContextControlFromProperty()
	if err != nil {
		return false, err
	}
	walk, callErr := updateControlRuntimeChildTokens(r.host, owner)
	live, err = r.after(owner, callErr)
	return walk.Completed && live && err == nil, err
}
