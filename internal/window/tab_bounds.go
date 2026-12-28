//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

type tabControl struct {
	node       nodeRef
	kind, name string
	value      int32
	spin       *formSpinBox
}

type TabControl struct {
	Name, Kind string
	Value      float64
	ItemCount  int `json:",omitempty"`
	Bounds     [4]float32
}

func (t *DialogTree) TabControlBounds() ([]TabControl, error) {
	if t == nil {
		return nil, nil
	}
	if !t.alive() {
		return nil, errDialogTreeRetired
	}
	if e := t.window.check(); e != nil {
		return nil, e
	}
	s := scene{w: t.window}
	var rows []TabControl
	for _, n := range t.tabControls {
		if s.integer(n.node, "is_visible_in_tree") == 0 {
			continue
		}
		v := TabControl{Name: n.name, Kind: n.kind, Value: float64(n.value)}
		if n.spin != nil {
			v.Value = float64(n.spin.state.value.Value)
		}
		if n.kind == "DropDown" {
			v.ItemCount = s.integer(n.node, "get_item_count")
		}
		var f C.x5_win_error
		if C.x5_control_rect(t.window.native, unsafe.Pointer(n.node), (*C.float)(unsafe.Pointer(&v.Bounds[0])), &f) == 0 {
			return nil, errors.New(C.GoString(&f.text[0]))
		}
		rows = append(rows, v)
	}
	return rows, s.err
}

func (s *scene) setTabSliderTrack(c *tabValueControl, width int32, origin int) {
	edge := 2
	if c.vertical {
		edge = 3
	}
	s.set(c.node, "set_anchor", edge, 0.0)
	s.set(c.node, "set_offset", edge-2, float64(origin))
	s.set(c.node, "set_offset", edge, float64(origin)+float64(max(1, width)))
}
