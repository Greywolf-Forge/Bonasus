package gfc

import "errors"

type controlRuntimeWindow24Source interface {
	RuntimeSourceWindow24() (controlRuntimeRegionWindow, error)
}
type controlRuntimeRegionWindow interface {
	RuntimeInvalidateRegionF8(region *controlRegion) error
}

type controlRuntimeMode2WindowManager interface {
	ControlRuntimeManager
	RuntimeRootPropertyBC() (ControlContextProperty, error)
	RuntimeWindow12C() (controlRuntimeRegionWindow, error)
}
type controlRuntimeSecondaryFollowHost interface {
	controlRuntimeChildRegionHost
	RuntimeContainerProperty(ActivityRef) (ControlContextProperty, error)
}
type controlRuntimeRegionWindowResult struct {
	Window    controlRuntimeRegionWindow
	Completed bool
}

func resolveControlRuntimeWindowZero(host controlRuntimeSecondaryFollowHost, self ActivityRef) (result controlRuntimeRegionWindowResult, err error) {
	if host == nil {
		return result, errControlRuntimeChildren
	}
	defer func() {
		live, after := host.Current(self)
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	r := controlRuntimeChildRun{host, self}
	live, err := r.after(self, nil)
	if err != nil || !live {
		return result, err
	}
	b8, err := host.RuntimeControlWindow(self)
	if err != nil {
		return result, err
	}
	if b8 != nil {
		source, ok := b8.(controlRuntimeWindow24Source)
		if !ok {
			return result, errControlRuntimeChildren
		}
		window, callErr := source.RuntimeSourceWindow24()
		live, after := r.after(self, callErr)
		if after != nil || !live {
			return result, after
		}
		return controlRuntimeRegionWindowResult{Window: window, Completed: true}, nil
	}
	manager, err := host.RuntimeControlManager(self)
	if err != nil {
		return result, err
	}
	if manager == nil {
		return controlRuntimeRegionWindowResult{Completed: true}, nil
	}
	view, ok := manager.(controlRuntimeMode2WindowManager)
	if !ok {
		return result, errControlRuntimeChildren
	}
	root, err := view.RuntimeRootPropertyBC()
	if err != nil {
		return result, err
	}
	if root == nil {
		return result, errControlRuntimeChildren
	}
	parent, err := host.ContextParentProperty(self)
	if err != nil {
		return result, err
	}
	if sameControlContextProperty(parent, root) {
		mode, readErr := manager.RuntimeMode11C()
		if readErr != nil {
			return result, readErr
		}
		if mode == 2 {
			window, readErr := view.RuntimeWindow12C()
			if readErr != nil {
				return result, readErr
			}
			return controlRuntimeRegionWindowResult{Window: window, Completed: true}, nil
		}
	}
	return controlRuntimeRegionWindowResult{Completed: true}, nil
}

type controlRuntimeBoundsWindow interface {
	RuntimeWindowBoundsD0(*ControlBounds) (uint8, error)
}

type controlRuntimeSecondaryInvalidateHost interface {
	RuntimeInvalidateZero224(ActivityRef) (completed bool, err error)
}

type controlRuntimeSecondaryDirtyManager interface {
	StoreRuntimeSecondaryDirty16C(uint32)
}

func markControlRuntimeManagerDirty(host controlRuntimeSecondaryFollowHost, self ActivityRef) (uint32, error) {
	manager, err := host.RuntimeControlManager(self)
	if err != nil || manager == nil {
		return 0, err
	}
	fields, ok := manager.(controlRuntimeSecondaryDirtyManager)
	if !ok {
		return 0, errControlRuntimeChildren
	}
	fields.StoreRuntimeSecondaryDirty16C(1)
	return 1, nil
}

func notifyControlRuntimeSecondaryWindow(r controlRuntimeChildRun, window controlRuntimeRegionWindow) (result controlRuntimeContextResult, err error) {
	boundsWindow, ok := window.(controlRuntimeBoundsWindow)
	if !ok {
		return result, errControlRuntimeChildren
	}
	bounds := ControlBounds{0, 0, 0x7d00, 0x7d00}
	al, callErr := boundsWindow.RuntimeWindowBoundsD0(&bounds)
	live, err := r.after(r.self, callErr)
	if err != nil || !live {
		return result, err
	}
	if al != 0 {
		dx, dy := -bounds.Left, -bounds.Top
		bounds.Left += dx
		bounds.Right += dx
		bounds.Top += dy
		bounds.Bottom += dy
	}
	var local controlRegion
	initControlRuntimeRegionInclusive(r.host, &local, bounds)
	defer local.disposeStorage(r.host)
	secondary, err := r.host.RuntimeSecondaryState(r.self)
	if err != nil {
		return result, err
	}

	if local.count != 0 {
		if secondary == nil {
			return result, errControlRuntimeChildren
		}
		local.subtractRegion(r.host, &secondary.region1C)
	}
	live, err = r.after(r.self, window.RuntimeInvalidateRegionF8(&local))
	if err != nil || !live {
		return result, err
	}
	return controlRuntimeContextResult{AL: 1, Completed: true}, nil
}

func notifyControlRuntimeSecondaryFall(host controlRuntimeSecondaryFollowHost, self ActivityRef) (result controlRuntimeContextResult, err error) {
	if host == nil {
		return result, errControlRuntimeChildren
	}
	defer func() {
		live, after := host.Current(self)
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	r := controlRuntimeChildRun{host, self}
	live, err := r.after(self, nil)
	if err != nil || !live {
		return result, err
	}
	manager, err := host.RuntimeControlManager(self)
	if err != nil {
		return result, err
	}
	if manager == nil {
		return controlRuntimeContextResult{AL: 1, Completed: true}, nil
	}
	secondary, err := host.RuntimeSecondaryState(self)
	if err != nil {
		return result, err
	}
	resolved, err := resolveControlRuntimeWindowZero(host, self)
	if err != nil || !resolved.Completed {
		return result, err
	}
	if secondary != nil {
		if resolved.Window != nil {
			return notifyControlRuntimeSecondaryWindow(r, resolved.Window)
		}

		if _, err := markControlRuntimeManagerDirty(host, self); err != nil {
			return result, err
		}
		invalidate, ok := host.(controlRuntimeSecondaryInvalidateHost)
		if !ok {
			return result, errControlRuntimeChildren
		}
		completed, callErr := invalidate.RuntimeInvalidateZero224(self)
		live, after := r.after(self, callErr)
		if after != nil || !live || !completed {
			return result, after
		}
	} else if resolved.Window != nil {
		live, err = r.after(self, resolved.Window.RuntimeInvalidateRegionF8(nil))
		if err != nil || !live {
			return result, err
		}
		return controlRuntimeContextResult{AL: 1, Completed: true}, nil
	}
	property, err := host.RuntimeContainerProperty(self)
	if err != nil {
		return result, err
	}
	if property == nil {
		return controlRuntimeContextResult{AL: 1, Completed: true}, nil
	}
	isControl, callErr := property.IsContextControl()
	live, err = r.after(self, callErr)
	if err != nil || !live {
		return result, err
	}
	if isControl {
		fresh, readErr := host.RuntimeContainerProperty(self)
		if readErr != nil {
			return result, readErr
		}
		if fresh == nil {

			return result, errControlRuntimeChildren
		}
		owner, readErr := fresh.ContextControlFromProperty()
		if readErr != nil {
			return result, readErr
		}
		walk, nestedErr := updateControlRuntimeChildRegions(host, owner, 1, ControlFocusTarget{Ref: self, Present: true})
		live, err = r.after(owner, nestedErr)
		if err != nil || !live || !walk.Completed {
			return result, err
		}
	}
	return controlRuntimeContextResult{AL: 1, Completed: true}, nil
}
