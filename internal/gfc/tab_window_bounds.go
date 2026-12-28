package gfc

import "errors"

func (o *Owner) TabWindowBounds(id uint64) (Rect, error) {
	d := o.readDialog(id)
	if d == nil || d.Tool != nil || d.Width <= 0 || d.Height <= 0 {
		return Rect{}, errors.New("missing sized Tab window")
	}
	x, y := d.WindowX, d.WindowY
	if !d.Positioned {
		x, y = (o.clientWidth-d.Width)/2, (o.clientHeight-d.Height)/2
	}
	return Rect{X: x, Y: y, Width: d.Width, Height: d.Height}, nil
}

func (o *Owner) RestoreTabWindow(id uint64, bounds Rect) error {
	if !o.active {
		return errors.New("restore Tab outside script transaction")
	}
	if bounds.Width <= 0 || bounds.Height <= 0 {
		return errors.New("invalid saved Tab geometry")
	}
	d, err := o.edit(id)
	if err != nil {
		return err
	}
	if d.Tool != nil {
		return errors.New("palette placement requires ToolBounds")
	}
	d.WindowX, d.WindowY, d.Positioned = bounds.X, bounds.Y, true
	d.Width, d.Height = bounds.Width, bounds.Height
	o.rebuildTabs()
	return nil
}

func (o *Owner) PlaceAboveInterface(id uint64) error {
	if !o.active {
		return errors.New("place Tab outside script transaction")
	}
	d, err := o.edit(id)
	if err != nil {
		return err
	}
	if d.Modal || d.Native != nil || d.Tool != nil {
		return errors.New("expected a nonmodal Tab window")
	}
	if !d.AboveInterface {
		d.AboveInterface = true
		o.rebuildTabs()
	}
	return nil
}
