package gfc

import "errors"

type ControlRuntimeEndpoint interface {
	ReleaseEndpointZero() error
}

type ControlRuntimeWindow interface {
	QueryRuntimeEndpoint(mode, zero uint32) (ControlRuntimeEndpoint, error)
}

type ControlRuntimeManager interface {
	RuntimeMode11C() (uint32, error)
	RuntimeWindow134() (ControlRuntimeWindow, error)
	RuntimeEndpoint13C() (ControlRuntimeEndpoint, error)
}

type ControlRuntimeEndpointHost interface {
	ControlContextHost
	RuntimeControlManager(ActivityRef) (ControlRuntimeManager, error)
	RuntimeControlWindow(ActivityRef) (ControlRuntimeWindow, error)
}

type ControlRuntimeEndpointResolution struct {
	Endpoint  ControlRuntimeEndpoint
	Completed bool
}

func ResolveControlRuntimeEndpoint(host ControlRuntimeEndpointHost, self ActivityRef) (result ControlRuntimeEndpointResolution, err error) {
	if host == nil {
		return result, ErrControlContextAdapter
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
	m, err := host.RuntimeControlManager(self)
	if err != nil {
		return result, err
	}
	if m != nil {
		endpoint, e := m.RuntimeEndpoint13C()
		if e != nil {
			return result, e
		}
		if endpoint != nil {
			result.Endpoint, result.Completed = endpoint, true
			return result, nil
		}
	}
	window, complete, err := resolveControlRuntimeWindow(host, self)
	if err != nil || !complete {
		return result, err
	}
	if window == nil {
		result.Completed = true
		return result, nil
	}
	result.Endpoint, err = window.QueryRuntimeEndpoint(2, 0)

	if result.Endpoint != nil {
		err = errors.Join(err, result.Endpoint.ReleaseEndpointZero())
	}
	result.Completed = err == nil
	return result, err
}

func resolveControlRuntimeWindow(host ControlRuntimeEndpointHost, self ActivityRef) (ControlRuntimeWindow, bool, error) {
	m, err := host.RuntimeControlManager(self)
	if err != nil {
		return nil, false, err
	}
	if m == nil {
		return nil, true, nil
	}
	mode, err := m.RuntimeMode11C()
	if err != nil {
		return nil, false, err
	}
	if mode != 1 {
		window, err := m.RuntimeWindow134()
		return window, err == nil, err
	}
	window, err := host.RuntimeControlWindow(self)
	if err != nil {
		return nil, false, err
	}
	if window != nil {
		return window, true, nil
	}
	r := controlContextRun{host: host, self: self}
	parent, complete, err := r.capturedParent()
	if err != nil || !complete {
		return nil, false, err
	}
	if !parent.Present {
		return nil, true, nil
	}
	window, err = host.RuntimeControlWindow(parent.Ref)
	return window, err == nil, err
}
