package gfc

func (w ScreenWidget) HasPanelAction() bool {
	return w.Kind == "Panel" && w.Parent != "" && !w.AutoPlaced
}

func (w ScreenWidget) HasAttachedAction() bool {
	return w.HasBitmapAction() || w.HasPanelAction()
}

type screenCursor struct {
	control    ActivityRef
	activation uint64
	name       string
}

func (c screenCursor) resolve(f *Frame) (*Screen, *ScreenWidget) {
	if f == nil || c.name == "" {
		return nil, nil
	}
	s := f.screens[c.control.Screen]
	if s == nil || !s.Active || s.RootHidden || s.activation != c.activation {
		return nil, nil
	}
	idx, ok := s.named[c.name]
	if !ok || s.Widgets[idx].allocation != c.control.Allocation {
		return nil, nil
	}
	return s, &s.Widgets[idx]
}

func (f *Frame) cursorReceiver(i *Input, previous screenCursor) screenCursor {
	if i == nil || !i.IsScreen() || i.Cell != nil || i.Link != nil {
		return screenCursor{}
	}
	old, now, shown, live, err := f.screenInputPair(*i)
	if err != nil || live.Name == "" {
		return screenCursor{}
	}

	if live.Kind != "ActionText" && live.Kind != "ArtButton" && live.Kind != "ArtCheck" && !live.HasPanelAction() {
		return screenCursor{}
	}
	next := screenCursor{now.activityRef(live), now.activation, live.Name}
	if next != previous && !sameWidgetBranch(old, now, shown, live, true) {
		return screenCursor{}
	}
	return next
}

func (o *Owner) UpdateScreenCursor(hit *Input, notify func(code, screen int32, name string) error) error {
	const moveOn, moveOff = 4, 5
	if o.screenCursor.name == "" && hit == nil {
		return nil
	}
	frame := o.Snapshot()
	prev := o.screenCursor
	next := frame.cursorReceiver(hit, prev)
	if prev == next {
		return nil
	}
	o.screenCursor = screenCursor{}
	if s, w := prev.resolve(frame); s != nil && sameWidgetBranch(s, s, *w, *w, true) {
		if err := notify(moveOff, s.ID, prev.name); err != nil {
			return err
		}
	}

	if s, _ := next.resolve(o.Snapshot()); s != nil {
		if err := notify(moveOn, s.ID, next.name); err != nil {
			return err
		}
		o.screenCursor = next
	}
	return nil
}

func (o *Owner) VisitPointerScreens(visit func(int32) (bool, error)) (bool, error) {
	for pos := 0; pos < len(o.screenOrder); pos++ {
		s, _ := o.findScreen(o.screenOrder[pos])
		if s != nil && s.Active {
			stop, err := visit(s.ID)
			if stop || err != nil {
				return stop, err
			}
		}
	}
	return false, nil
}
