package gfc

import "errors"

const TabWindowPlace = TabWindowClose + 1

func (input Input) IsTabWindowPlace() bool {
	return input.Control == TabWindowPlace && input.Cell == nil && input.Frame != nil && input.Frame.dialogs[input.Dialog] != nil
}

const TabWindowCollapse = TabWindowPlace + 1

func (d *Dialog) HasWindowCollapse() bool { return d != nil && d.Tool != nil && d.Tool.CollapseBox }

func (input Input) IsTabWindowCollapse() bool {
	return input.Control == TabWindowCollapse && input.Cell == nil && input.Frame != nil && input.Frame.dialogs[input.Dialog].HasWindowCollapse()
}

func (input Input) IsTabWindowButton() bool {
	return input.IsTabWindowClose() || input.IsTabWindowCollapse()
}

func (input Input) windowOnly() bool { return input.IsTabWindowButton() || input.IsTabWindowPlace() }

func (o *Owner) collapseWindow(id uint64) error {
	d, err := o.edit(id)
	if err != nil {
		return err
	}
	d.Tool.Collapsed = !d.Tool.Collapsed
	o.rebuildTabs()
	return nil
}

func (o *Owner) placeWindow(id uint64, b Rect) error {
	if b.Width < 0 || b.Height < 0 || (b.Width == 0) != (b.Height == 0) {
		return errors.New("invalid dragged Window extent")
	}
	d, err := o.edit(id)
	if err != nil {
		return err
	}
	if b.Width > 0 {
		d.Width, d.Height = b.Width, b.Height
	}
	d.WindowX, d.WindowY, d.Positioned = b.X, b.Y, true
	if d.Tool != nil && d.Width > 0 {
		d.Tool.Bounds = Rect{X: b.X, Y: b.Y, Width: d.Width, Height: d.Height}
	}
	o.rebuildTabs()
	return nil
}
