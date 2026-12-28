package gfc

import "errors"

func ReadControlBoundsRelativeToProperty(host ControlContextHost, self ActivityRef, targetProperty ControlContextProperty) (bounds ControlBounds, completed bool, err error) {
	if host == nil {
		return bounds, false, ErrControlContextAdapter
	}
	defer func() {
		live, after := host.Current(self)
		err = errors.Join(err, after)
		completed = completed && live && err == nil
	}()
	r := controlContextRun{host: host, self: self}
	live, err := r.current(self)
	if err != nil || !live {
		return bounds, false, err
	}
	token, err := host.ContextQueryClass(ControlContextBoundsQuery)
	if err != nil {
		return bounds, false, err
	}
	var target ControlFocusTarget
	if targetProperty != nil {
		var callErr error
		target, callErr = targetProperty.QueryContextControl(token)
		live, err = r.after(self, callErr)
		if err != nil || !live {
			return bounds, false, err
		}
	}
	if !target.Present {
		rect, e := host.ReadControlRect(self)
		if e != nil {
			return bounds, false, e
		}
		return ControlBounds{rect.X, rect.Y, rect.X + rect.Width - 1, rect.Y + rect.Height - 1}, true, nil
	}
	live, err = r.current(target.Ref)
	if err != nil || !live {
		return bounds, false, err
	}
	var dx, dy int32
	if target.Ref != self {
		node := self
		for {
			live, err = r.current(node)
			if err != nil || !live {
				return bounds, false, err
			}
			parent, callErr := host.FocusParentControl(node)
			live, err = r.after(node, callErr)
			if err != nil || !live {
				return bounds, false, err
			}
			rect, e := host.ReadControlRect(node)
			if e != nil {
				return bounds, false, e
			}
			dx += rect.X
			dy += rect.Y
			if !parent.Present {
				break
			}
			words, e := host.ReadFocusWords(node)
			if e != nil {
				return bounds, false, e
			}
			if words.Primary&8 == 0 && words.Dynamic&0x300 == 0 {
				live, err = r.current(parent.Ref)
				if err != nil || !live {
					return bounds, false, err
				}
				offsets, e := host.ReadControlBoundsParentWords(parent.Ref)
				if e != nil {
					return bounds, false, e
				}
				dx += offsets.AtA0 + offsets.At90
				dy += offsets.AtA4 + offsets.At94
			}
			if parent.Ref == target.Ref {
				break
			}
			node = parent.Ref
		}
	}

	rect, err := host.ReadControlRect(self)
	if err != nil {
		return bounds, false, err
	}
	return ControlBounds{dx, dy, dx + rect.Width - 1, dy + rect.Height - 1}, true, nil
}
