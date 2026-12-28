package gfc

import "errors"

type controlRuntimeSupplier interface {
	CaptureRuntimeSupplierCalls() (controlRuntimeSupplierCalls, error)
}
type controlRuntimeSupplierCalls interface {
	RuntimeSupplierValue64() (uint32, error)

	CreateRuntimeSupplierSurface74(width, height int32, token uint32) (controlRuntimeSurface, error)
}
type controlRuntimeFormatProvider interface {
	RuntimeSurfaceFormat20() (uint32, error)
}

type controlRuntimeSurfaceManager interface {
	RuntimeFlagsEC() (uint32, error)
	RuntimeMode11C() (uint32, error)
	RuntimeSupplier128() (controlRuntimeSupplier, error)
	RuntimeSupplier134() (controlRuntimeSupplier, error)
	RuntimeFormat138() (controlRuntimeFormatProvider, error)
}

type controlRuntimeSurfaceHost interface {
	ControlContextHost
	controlRuntimeStringStorage

	RuntimeControlSupplier(ActivityRef) (controlRuntimeSupplier, error)

	RuntimeGenericName() (*controlRuntimeCStringView, error)

	RuntimeStringSentinel() (*controlRuntimeStringBlock, error)

	LookupRuntimeProvider18(controlRuntimeCStringView) (controlRuntimeVariantView, error)

	controlRuntimeWrapperAllocator
}

type controlRuntimeSurfaceResult struct {
	Surface   controlRuntimeSurface
	Completed bool
}

func controlRuntimeSurfaceCurrent(host controlRuntimeSurfaceHost, self ActivityRef, callErr error) (bool, error) {
	live, err := host.Current(self)
	err = errors.Join(callErr, err)
	return live && err == nil, err
}

func createControlRuntimeSurfaceZero(host controlRuntimeSurfaceHost, self ActivityRef, manager controlRuntimeSurfaceManager, dx, dy, width, height int32) (result controlRuntimeSurfaceResult, err error) {
	if host == nil || manager == nil {
		return result, errControlRuntimeProvider
	}

	defer func() {
		live, after := host.Current(self)
		err = errors.Join(err, after)
		if !live || err != nil || !result.Completed {
			if result.Surface != nil {
				err = errors.Join(err, result.Surface.ReleaseEndpointZero())
				result.Surface = nil
			}
			result.Completed = false
		}
	}()
	live, err := controlRuntimeSurfaceCurrent(host, self, nil)
	if err != nil || !live {
		return result, err
	}
	flags, err := manager.RuntimeFlagsEC()
	if err != nil {
		return result, err
	}
	if flags&0x10 == 0 {
		result.Completed = true
		return result, nil
	}
	mode, err := manager.RuntimeMode11C()
	if err != nil {
		return result, err
	}
	var supplier controlRuntimeSupplier
	if mode == 2 {
		supplier, err = manager.RuntimeSupplier134()
	} else {
		supplier, err = manager.RuntimeSupplier128()
	}
	if err != nil {
		return result, err
	}
	if supplier == nil {
		target, e := ResolveControlContextTarget(host, self)
		if e != nil || !target.Completed {
			return result, e
		}
		if !target.Present {
			return result, errControlRuntimeProvider
		}
		supplier, err = host.RuntimeControlSupplier(target.Target)
		if err != nil {
			return result, err
		}
	}
	if supplier != nil {
		calls, e := supplier.CaptureRuntimeSupplierCalls()
		if e != nil {
			return result, e
		}
		if calls == nil {
			return result, errControlRuntimeProvider
		}
		token, e := calls.RuntimeSupplierValue64()
		live, err = controlRuntimeSurfaceCurrent(host, self, e)
		if err != nil || !live {
			return result, err
		}
		result.Surface, e = calls.CreateRuntimeSupplierSurface74(width, height, token)
		live, err = controlRuntimeSurfaceCurrent(host, self, e)
		if err != nil || !live {
			return result, err
		}
		if result.Surface != nil {
			err = result.Surface.OffsetRuntimeSurface(dx, dy)
			result.Completed = err == nil
			return result, err
		}
	}
	return createControlRuntimeSurfaceFallback(host, self, manager, dx, dy, width, height)
}
