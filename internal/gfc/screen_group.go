package gfc

import "errors"

func (o *Owner) CloseScreenGroup(group int32, hide func(uint64) error) error {
	if !o.active || hide == nil {
		return errors.New("group close outside its screen owner")
	}
	if group < 0 {
		group = o.highestScreenGroup()
	}
	for pos := 0; pos < len(o.screenOrder); pos++ {
		id := o.screenOrder[pos]
		s, _ := o.findScreen(id)
		if s == nil || s.Group < group || s.AlwaysShown {
			continue
		}
		if e := hide(id); e != nil {
			return e
		}
	}
	return nil
}

func (o *Owner) highestScreenGroup() int32 {
	var group int32
	for _, handle := range o.screenOrder {
		if s, _ := o.findScreen(handle); s != nil {
			group = max(group, s.Group)
		}
	}
	return group
}

func (o *Owner) VisitKeyScreens(code int, down bool, notify func(int32) error, close func(uint64, int32) error, control func() error) (bool, error) {
	group := o.highestScreenGroup()
	handled := false
	for pos := 0; pos < len(o.screenOrder); pos++ {
		handle := o.screenOrder[pos]
		s, _ := o.findScreen(handle)
		if s == nil || !s.Active || s.mainSlot || s.Group != group {
			continue
		}
		if s.ID >= 0 {
			if err := notify(s.ID); err != nil {
				return handled, err
			}
		}
		if !down {
			continue
		}
		s, _ = o.findScreen(handle)
		if s == nil {
			continue
		}
		if s.CloseOnEscape && (code == 1 || code == 44 || code == 90) {
			if err := close(handle, s.ID); err != nil {
				return handled, err
			}
			handled = true
		} else if !s.PassInput {
			if err := control(); err != nil {
				return handled, err
			}

			if current, _ := o.findScreen(handle); current != nil && !current.PassInput {
				handled = true
			}
		}
	}
	return handled, nil
}

func (f *Frame) SameKeyGroup(old *Frame) bool {
	if !f.SameOwner(old) || f.BlocksScreenKeys() || old.BlocksScreenKeys() {
		return false
	}
	highest := func(v *Frame) int32 {
		var group int32
		for _, s := range v.screens {
			if !s.mainSlot {
				group = max(group, s.Group)
			}
		}
		return group
	}
	group := highest(f)
	if highest(old) != group {
		return false
	}
	var present int
	for handle, shown := range old.screens {
		if !shown.Active || shown.mainSlot || shown.Group != group {
			continue
		}
		now := f.screens[handle]
		if now == nil || !now.Active || now.activation != shown.activation || now.Group != group {
			return false
		}
		present++
	}
	if present == 0 {
		return false
	}
	for _, now := range f.screens {
		if now.Active && !now.mainSlot && now.Group == group {
			present--
			if present < 0 {
				return false
			}
		}
	}
	return present == 0
}
