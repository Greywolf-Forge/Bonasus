package gfc

import "errors"

type ControlLayoutRequestHost interface {
	Current(ActivityRef) (bool, error)
	LayoutManager(ActivityRef) (*ManagerLayoutSet, error)
	HasLayoutReceiver(ActivityRef) (bool, error)
	RetainLayoutControl(ActivityRef) (ManagerLayoutControl, error)
}

type ControlLayoutRequestResult struct {
	AL, Completed bool
}

func RequestControlLayout(host ControlLayoutRequestHost, self ActivityRef) (result ControlLayoutRequestResult, err error) {
	if host == nil {
		return result, ErrManagerLayoutValue
	}
	defer func() {
		live, after := host.Current(self)
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	current := func() (bool, error) { return host.Current(self) }
	live, err := current()
	if err != nil || !live {
		return result, err
	}
	manager, err := host.LayoutManager(self)
	if err != nil {
		return result, err
	}
	if manager == nil {
		result.Completed = true
		return result, nil
	}
	hasLayout, err := host.HasLayoutReceiver(self)
	if err != nil {
		return result, err
	}
	if !hasLayout {
		return ControlLayoutRequestResult{AL: true, Completed: true}, nil
	}
	local, err := host.RetainLayoutControl(self)
	if local != nil {
		defer func() { err = errors.Join(err, local.ReleaseLayoutControl()) }()
	}
	live, after := current()
	err = errors.Join(err, after)
	if local == nil && err == nil {
		err = ErrManagerLayoutValue
	}
	if err != nil || !live {
		return result, err
	}
	manager, err = host.LayoutManager(self)
	if err != nil {
		return result, err
	}
	if manager == nil {
		return result, ErrManagerLayoutValue
	}
	_, err = manager.Insert(local)

	live, after = manager.current()
	err = errors.Join(err, after)
	if err != nil || !live {
		return result, err
	}
	return ControlLayoutRequestResult{AL: true, Completed: true}, nil
}
