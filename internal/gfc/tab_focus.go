package gfc

import (
	"errors"
	"fmt"
	"strings"
)

func hasNamedTabFocus(kind string) bool {
	switch kind {
	case "Edit", "CheckBox", "RadioButton", "Button":
		return true
	}
	return false
}

func (f *Frame) TabFocusDestination(from PaintTarget, backward bool) (PaintTarget, bool) {
	d := f.dialogs[from.Owner]
	if !d.enabled() || from.Index < 0 || from.Index >= len(d.Nodes) {
		return PaintTarget{}, false
	}
	n := d.Nodes[from.Index]
	if !hasNamedTabFocus(n.Kind) || n.Disabled {
		return PaintTarget{}, false
	}
	path := n.FocusNext
	if backward {
		path = n.FocusPrevious
	}
	if path == "" {
		return PaintTarget{}, false
	}
	slot := from.Index
	separator := byte('/')
	for path != "" {
		end := strings.IndexAny(path, "/\\")
		if end < 0 {
			end = len(path)
		}
		part := path[:end]
		switch part {
		case "..":
			if separator == '/' {
				if slot < 0 {
					return PaintTarget{}, true
				}
				slot = d.Nodes[slot].Parent
				if slot < 0 && d.Native == nil {
					return PaintTarget{}, true
				}
			}
		case ".", "":
		default:
			parent := slot
			slot = -1
			for i := range d.Nodes {
				if d.Nodes[i].Parent == parent && d.Nodes[i].Name == part {
					slot = i
					break
				}
			}
			if slot < 0 {
				return PaintTarget{}, true
			}
		}
		if end == len(path) {
			break
		}
		separator, path = path[end], path[end+1:]
	}
	if slot < 0 {
		return PaintTarget{}, true
	}
	target := d.Nodes[slot]
	if target.Disabled || target.NoFocusAcquisition {
		return PaintTarget{}, true
	}
	return PaintTarget{Owner: from.Owner, Index: slot}, true
}

func (o *Owner) configureTabInput(id uint64, method string, args []any) error {
	d := o.readDialog(id)
	if d == nil {
		return nil
	}
	slot, ok := d.controls[args[0].(string)]
	if !ok {
		return nil
	}
	if method == "setKeyFocus" && (args[1] == "VoidSymbol" || args[2] == "") || method == "setTabFocus" && args[1] == "" && args[2] == "" {
		return nil
	}
	n := &d.Nodes[slot]
	if method == "setFocus" && hasNamedTabFocus(n.Kind) {
		if d.enabled() && !n.Disabled && !n.NoFocusAcquisition {
			o.tabFocus = PaintTarget{Owner: id, Index: slot}
		}
		return nil
	}
	if !hasNamedTabFocus(n.Kind) || n.Kind != "Edit" && method != "setTabFocus" && method != "setKeyFocus" {
		return fmt.Errorf("%s has no qualified receiver for %s", method, n.Kind)
	}
	if method == "setTabFocus" || method == "setKeyFocus" {
		next, previous := args[1].(string), args[2].(string)
		if method == "setKeyFocus" {
			switch next {
			case "Home":
				if n.Kind != "Edit" {
					return fmt.Errorf("unqualified %s key %q", n.Kind, next)
				}

				return nil
			case "Tab":
				next, previous = previous, ""
			default:
				return fmt.Errorf("unqualified %s key %q", n.Kind, next)
			}
		}
		if strings.HasPrefix(next, "/") || strings.HasPrefix(previous, "/") {
			return errors.New("absolute Tab focus targets require the retail root namespace")
		}
		if n.FocusNext != "" {
			next = n.FocusNext
		}
		if n.FocusPrevious != "" {
			previous = n.FocusPrevious
		}
		if next == n.FocusNext && previous == n.FocusPrevious {
			return nil
		}
		d, err := o.edit(id)
		if err != nil {
			return err
		}
		d.Nodes[slot].FocusNext, d.Nodes[slot].FocusPrevious = next, previous

		o.modelDirty = true
		return nil
	}

	policy := args[1].(string)
	noHit, noFocus := n.NoMouseHit, n.NoFocusAcquisition
	if method == "setHitTest" {
		switch policy {
		case "HitTestNoHit":
			noHit = true
		case "HitTestOn", "HitTestOff", "HitTestChildren", "HitTestDefault":
			noHit = false
		}
	} else {
		switch policy {
		case "MimicParent", "MimicParentFocus", "ChildFocusOnly":
			noFocus = true
		case "ChildFocus", "NormalFocus":
			noFocus = false
		}
	}
	if n.NoMouseHit == noHit && n.NoFocusAcquisition == noFocus {
		return nil
	}
	d, err := o.edit(id)
	if err != nil {
		return err
	}
	d.Nodes[slot].NoMouseHit, d.Nodes[slot].NoFocusAcquisition = noHit, noFocus
	o.recordPaint(PaintTarget{Owner: id, Index: slot, tabEditPolicy: true}, nil)
	return nil
}
