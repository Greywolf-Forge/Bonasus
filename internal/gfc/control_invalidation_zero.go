package gfc

import "errors"

var ErrControlInvalidationAdapter = errors.New("Control invalidation requires its physical property and manager")

type ControlInvalidationHost interface {
	ControlLayoutRequestHost
	ControlPendingProducerHost
	ProbeInvalidationProperty(ActivityRef) (bool, error)
	ReadInvalidationGuard(ActivityRef) (uint32, error)
	InvalidationManager(ActivityRef) (present bool, flags uint32, err error)
}

type ControlInvalidationResult struct {
	AL              bool
	LayoutRequested bool
	Invoked         bool
	Completed       bool
}

func InvalidateControlZero(host ControlInvalidationHost, self ActivityRef) (result ControlInvalidationResult, err error) {
	if host == nil {
		return result, ErrControlInvalidationAdapter
	}
	defer func() {
		live, after := host.Current(self)
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	live, err := host.Current(self)
	if err != nil || !live {
		return result, err
	}
	allowed, callErr := host.ProbeInvalidationProperty(self)
	live, after := host.Current(self)
	err = errors.Join(callErr, after)
	if err != nil || !live {
		return result, err
	}
	if !allowed {
		result.Completed = true
		return result, nil
	}
	guard, err := host.ReadInvalidationGuard(self)
	if err != nil {
		return result, err
	}
	if guard != 0 {
		result.Completed = true
		return result, nil
	}
	result.LayoutRequested = true
	layout, err := RequestControlLayout(host, self)
	if err != nil || !layout.Completed {
		return result, err
	}

	present, flags, err := host.InvalidationManager(self)
	if err != nil {
		return result, err
	}
	if !present || flags&0x100 == 0 {
		result.AL, result.Completed = true, true
		return result, nil
	}
	completion, raw, err := sendControlPendingLocal(host, self, ControlPendingContext, 4, 0)
	result.Invoked, result.Completed = completion.Invoked, completion.Completed
	result.AL = raw != 0
	return result, err
}
