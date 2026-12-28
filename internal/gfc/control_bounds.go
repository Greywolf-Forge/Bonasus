package gfc

import "errors"

var ErrControlBoundsAdapter = errors.New("control bounds requires an existing graph host")

type ControlBounds struct {
	Left, Top, Right, Bottom int32
}

type ControlBoundsParentWords struct {
	AtA0, At90, AtA4, At94 int32
}

type ControlBoundsHost interface {
	Current(ActivityRef) (bool, error)
	ReadControlRect(ActivityRef) (Rect, error)
	ReadFocusWords(ActivityRef) (ControlFocusWords, error)
	FocusParentControl(ActivityRef) (ControlFocusTarget, error)
	ReadControlBoundsParentWords(ActivityRef) (ControlBoundsParentWords, error)
}

func ReadControlBounds(host ControlBoundsHost, self ActivityRef) (bounds ControlBounds, completed bool, err error) {
	if host == nil {
		return bounds, false, ErrControlBoundsAdapter
	}
	live, err := host.Current(self)
	if err != nil || !live {
		return bounds, false, err
	}
	rect, err := host.ReadControlRect(self)
	if err != nil {
		return bounds, false, err
	}
	words, err := host.ReadFocusWords(self)
	if err != nil {
		return bounds, false, err
	}
	bounds = ControlBounds{
		Left: rect.X, Top: rect.Y,
		Right: rect.X + rect.Width - 1, Bottom: rect.Y + rect.Height - 1,
	}
	if words.Primary&8 != 0 || words.Dynamic&0x300 != 0 {
		return bounds, true, nil
	}

	parent, callErr := host.FocusParentControl(self)
	live, currentErr := host.Current(self)
	err = errors.Join(callErr, currentErr)
	if err != nil || !live {
		return bounds, false, err
	}
	if !parent.Present {
		return bounds, true, nil
	}
	live, err = host.Current(parent.Ref)
	if err != nil || !live {
		return bounds, false, err
	}
	offsets, err := host.ReadControlBoundsParentWords(parent.Ref)
	if err != nil {
		return bounds, false, err
	}
	dx, dy := offsets.AtA0+offsets.At90, offsets.AtA4+offsets.At94
	bounds.Left += dx
	bounds.Right += dx
	bounds.Top += dy
	bounds.Bottom += dy
	return bounds, true, nil
}
