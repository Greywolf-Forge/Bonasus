package gfc

import "errors"

func createControlRuntimeSurfaceFallback(host controlRuntimeSurfaceHost, self ActivityRef, manager controlRuntimeSurfaceManager, dx, dy, width, height int32) (result controlRuntimeSurfaceResult, err error) {
	var text controlRuntimeString
	var sentinel *controlRuntimeStringBlock
	var stringLive bool
	var resource controlRuntimeResource
	var initial, extra bool
	var wrapper controlRuntimeWrapper
	freeString := func() {
		if stringLive {
			stringLive = false
			text.dispose(host, sentinel)
		}
	}
	releaseExtra := func() {
		if extra {
			extra = false
			err = errors.Join(err, resource.ReleaseRuntimeResourceZero())
		}
	}
	releaseInitial := func() {
		if initial {
			initial = false
			err = errors.Join(err, resource.ReleaseRuntimeResourceZero())
		}
	}
	releaseWrapper := func() {
		if wrapper != nil {
			captured := wrapper
			wrapper = nil
			err = errors.Join(err, captured.ReleaseRuntimeWrapperZero())
		}
	}

	defer func() {
		freeString()
		releaseExtra()
		releaseWrapper()
		releaseInitial()
		if err != nil {
			result.Completed = false
		}
	}()
	input, e := host.RuntimeGenericName()
	if e != nil {
		return result, e
	}
	if input == nil {
		return result, errControlRuntimeProvider
	}
	sentinel, e = host.RuntimeStringSentinel()
	if e != nil {
		return result, e
	}
	if sentinel == nil {
		return result, errControlRuntimeProvider
	}
	text.initCString(host, input, sentinel)
	stringLive = true
	value, e := host.LookupRuntimeProvider18(text.payload())
	if e != nil {
		return result, e
	}
	descriptor, e := selectControlRuntimeDescriptor(value)
	if e != nil {
		return result, e
	}
	resource, e = createControlRuntimeResource(descriptor)
	initial = resource != nil
	if e != nil {
		return result, e
	}
	if resource != nil {
		extra = true
		e = resource.RetainRuntimeResource()
	}

	freeString()
	live, e := controlRuntimeSurfaceCurrent(host, self, e)
	if e != nil || !live {
		return result, e
	}
	formatProvider, e := manager.RuntimeFormat138()
	if e != nil {
		return result, e
	}
	format := uint32(0x618888)
	if formatProvider != nil {
		format, e = formatProvider.RuntimeSurfaceFormat20()
		live, e = controlRuntimeSurfaceCurrent(host, self, e)
		if e != nil || !live {
			return result, e
		}
	}

	if resource == nil {
		result.Completed = true
		return result, nil
	}
	wrapper, e = createControlRuntimeWrapper5C(host)
	if e != nil {
		return result, e
	}
	if wrapper == nil {
		result.Completed = true
		return result, nil
	}
	live, e = controlRuntimeSurfaceCurrent(host, self, nil)
	if e != nil || !live {
		return result, e
	}
	rawAL, e := wrapper.InitializeRuntimeWrapper(format, width, height)
	if e != nil {
		return result, e
	}
	if rawAL == 0 {
		result.Completed = true
		return result, nil
	}
	live, e = controlRuntimeSurfaceCurrent(host, self, nil)
	if e != nil || !live {
		return result, e
	}
	releaseExtra()
	live, e = controlRuntimeSurfaceCurrent(host, self, err)
	if e != nil || !live {
		return result, e
	}
	result.Surface, e = resource.CreateRuntimeSurface(wrapper, 0, 0)
	err = errors.Join(err, e)
	if result.Surface == nil {
		releaseInitial()
		releaseWrapper()
		result.Completed = err == nil
		return result, err
	}
	initial = false
	if err == nil {
		live, e = controlRuntimeSurfaceCurrent(host, self, nil)
		err = errors.Join(err, e)
		if live && err == nil {
			err = result.Surface.OffsetRuntimeSurface(dx, dy)
		}
		if !live {
			releaseWrapper()
			return result, err
		}
	}
	releaseWrapper()
	result.Completed = err == nil
	return result, err
}
