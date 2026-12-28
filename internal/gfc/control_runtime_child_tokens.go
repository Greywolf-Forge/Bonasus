package gfc

import "errors"

func updateControlRuntimeChildTokens(host controlRuntimeChildRegionHost, self ActivityRef) (result controlRuntimeContextResult, err error) {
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
	resolved, err := ResolveControlRuntimeEndpoint(host, self)
	if err != nil || !resolved.Completed {
		return result, err
	}
	if resolved.Endpoint == nil {
		return controlRuntimeContextResult{Completed: true}, nil
	}
	c, err := host.RuntimeContext(self)
	if err != nil {
		return result, err
	}
	needsSetup := c == nil
	if !needsSetup {
		list, readErr := host.RuntimeChildren(self)
		if readErr != nil {
			return result, readErr
		}
		needsSetup = (c.token04 != 0) != (list != nil)
	}
	if needsSetup {
		list, readErr := host.RuntimeChildren(self)
		if readErr != nil {
			return result, readErr
		}
		setup, callErr := setupControlRuntimeTokens(host, self, runtimeChildrenPresenceWord(list))
		live, after := r.after(self, callErr)
		if after != nil || !live || !setup.Completed {
			return result, after
		}
		if setup.AL == 0 {
			return controlRuntimeContextResult{Completed: true}, nil
		}
	}
	list, err := host.RuntimeChildren(self)
	if err != nil {
		return result, err
	}
	if list == nil {
		return controlRuntimeContextResult{AL: 1, Completed: true}, nil
	}
	endpoint, ok := resolved.Endpoint.(controlRuntimeChildrenEndpoint)
	if !ok {
		return result, errControlRuntimeChildren
	}
	c, err = r.context(self)
	if err != nil {
		return result, err
	}
	live, err = r.after(self, endpoint.RuntimeTokenCC(c.token04))
	if err != nil || !live {
		return result, err
	}
	c, err = r.context(self)
	if err != nil {
		return result, err
	}
	live, err = r.after(self, endpoint.RuntimeTokenC0(c.token04))
	if err != nil || !live {
		return result, err
	}
	list, err = host.RuntimeChildren(self)
	if err != nil {
		return result, err
	}
	count, err := countControlRuntimeChildren(list)
	if err != nil {
		return result, err
	}
	for index := int32(count - 1); index >= 0; index-- {
		child, readErr := r.child(uint32(index))
		if readErr != nil {
			return result, readErr
		}
		live, after := r.after(child, nil)
		if after != nil || !live {
			return result, after
		}
		c, err = host.RuntimeContext(child)
		if err != nil {
			return result, err
		}
		if c == nil {
			children, readErr := host.RuntimeChildren(child)
			if readErr != nil {
				return result, readErr
			}
			setup, callErr := setupControlRuntimeTokens(host, child, runtimeChildrenPresenceWord(children))
			live, after = r.after(child, callErr)
			if after != nil || !live || !setup.Completed {
				return result, after
			}
			if setup.AL == 0 {
				continue
			}
		}
		c, err = r.context(child)
		if err != nil {
			return result, err
		}
		live, after = r.after(child, endpoint.RuntimeTokenD0(c.token00))
		if after != nil || !live {
			return result, after
		}
	}

	live, err = r.after(self, endpoint.RuntimeCommitC8())
	if err != nil || !live {
		return result, err
	}
	walk, callErr := updateControlRuntimeChildRegions(host, self, 1, ControlFocusTarget{})
	live, err = r.after(self, callErr)
	if err != nil || !live || !walk.Completed {
		return result, err
	}

	return controlRuntimeContextResult{AL: 1, Completed: true}, nil
}
