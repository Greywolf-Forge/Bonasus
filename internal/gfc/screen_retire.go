package gfc

import (
	"errors"
	"slices"
)

func (o *Owner) RebuildMainScreen(show func() error) error {
	if !o.active || show == nil {
		return errors.New("Main recreation outside its screen transaction")
	}
	before := o.mainScreen()
	if before == nil {
		return nil
	}
	if err := o.retireScreen(before); err != nil {
		return err
	}
	return show()
}

func (o *Owner) EndWorldScreens(hide func(uint64) error) error {
	if !o.active || hide == nil {
		return errors.New("world screen reset outside its transaction")
	}
	for {
		if err := o.retireRegistered(hide, nil, true); err != nil {
			return err
		}
		main := o.mainScreen()
		if main == nil {
			return nil
		}
		if main.Active {
			if err := hide(main.handle); err != nil {
				return err
			}
			main = o.mainScreen()
			if main == nil || main.Active {
				return errors.New("Main still changing during world retirement")
			}
		}
		if err := o.retireScreen(main); err != nil {
			return err
		}
	}
}

func (o *Owner) retireScreen(s *Screen) error {
	if o.screenChanges == nil {
		o.screenChanges = make(map[uint64]*Screen)
	}
	if err := o.activity.append(ActivityOp{Kind: ActivityRootRetire, Target: ActivityRef{Screen: s.handle}}); err != nil {
		return err
	}
	o.screenChanges[s.handle] = nil
	if err := o.privateModelsForScreen(s, 3); err != nil {
		return err
	}
	if err := o.retireShip(s); err != nil {
		return err
	}
	o.showTimers.clear(s.handle)
	o.hierarchyDirty = true
	return nil
}

func (o *Owner) RequestScreenClose(handle uint64) error {
	s, staged := o.findScreen(handle)
	if !o.active || s == nil {
		return errors.New("missing GFC close source")
	}
	if s.closeRequested {
		return nil
	}
	if !staged {
		s = s.clone()
		if o.screenChanges == nil {
			o.screenChanges = make(map[uint64]*Screen)
		}
		o.screenChanges[handle] = s
	}
	s.closeRequested = true
	o.hierarchyDirty = true
	return nil
}

func (o *Owner) ManageHiddenScreens(hide func(uint64) error, removed func() error) error {
	return o.retireRegistered(hide, removed, false)
}

func (o *Owner) BeginWorldScreens(hide func(uint64) error) error {
	return o.retireRegistered(hide, nil, true)
}

func (o *Owner) retireRegistered(hide func(uint64) error, removed func() error, all bool) error {
	if !o.active {
		return errors.New("GFC retirement outside its transaction")
	}
	for pos := 0; pos < len(o.screenOrder); {
		handle := o.screenOrder[pos]
		s, _ := o.findScreen(handle)
		if s == nil || (!all && !s.closeRequested) {
			pos++
			continue
		}
		if s.Active {
			if e := hide(handle); e != nil {
				return e
			}
			s, _ = o.findScreen(handle)
		}
		if s == nil {
			return errors.New("GFC close callback lost its registration")
		}
		if !all && s.Persistent {
			pos++
			continue
		}
		if pos >= len(o.screenOrder) || o.screenOrder[pos] != handle {

			continue
		}
		if err := o.retireScreen(s); err != nil {
			return err
		}
		o.screenOrder = slices.Delete(slices.Clone(o.screenOrder), pos, pos+1)
		if !all {
			if e := removed(); e != nil {
				return e
			}
		}
	}
	return nil
}

func (e ScreenEvent) ObserveClose(f *Frame) ScreenEvent {
	if e.CloseRequested && f != nil {
		s := f.screens[e.handle]
		e.Closed = s == nil || !s.Active || s.activation != e.activation
	}
	return e
}
