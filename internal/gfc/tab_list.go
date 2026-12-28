package gfc

import (
	"errors"
	"math"
	"slices"
)

func (o *Owner) SetTabList(id uint64, parent, name string, rows []string, onSelect Callback) error {
	if !o.active || name == "" || len(rows) > math.MaxInt32 {
		return errors.New("invalid Tab ListBox request")
	}
	d, err := o.edit(id)
	if err != nil {
		return err
	}
	container, err := d.parent(parent)
	if err != nil {
		return err
	}
	if at, ok := d.controls[name]; ok {
		n := &d.Nodes[at]
		if n.Kind != "ListBox" || n.Parent != container {
			return errors.New("Tab ListBox target changed")
		}
		n.Action = onSelect
		n.inputGeneration++
		n.Items = slices.Clone(rows)
	} else {
		n := Node{Kind: "ListBox", Action: onSelect, Name: name, Parent: container, Items: slices.Clone(rows), Layout: []string{"LAYOUT_SIZE_HEXPANDING", "LAYOUT_SIZE_VEXPANDING"}}
		if err := o.applyNamedStyle(&n.NamedStyle, tableStyleNames[0]); err != nil {
			return err
		}
		d.append(n)
	}
	o.rebuildTabs()
	return nil
}

func (o *Owner) ReplaceTabChoices(id uint64, name string, items []string, selected int32) error {
	if !o.active || selected < 0 || int(selected) >= len(items) || len(items) > math.MaxInt32 {
		return errors.New("invalid Tab choices")
	}
	d, e := o.edit(id)
	if e != nil {
		return e
	}
	at, ok := d.controls[name]
	if !ok || d.Nodes[at].Kind != "DropDown" {
		return errors.New("missing Tab dropdown")
	}
	n := &d.Nodes[at]
	if !slices.Equal(n.Items, items) || n.Value != selected {
		n.Items, n.Value = slices.Clone(items), selected
		n.inputGeneration++
		o.rebuildTabs()
	}
	return nil
}

func (f *Frame) DialogVisible(id uint64) bool {
	return f != nil && f.dialogs[id].enabled()
}
