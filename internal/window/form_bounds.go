//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gfc"
)

type FormBounds struct {
	Serial              uint64
	Kind, Header, Label string
	PullDownValue       *int32   `json:",omitempty"`
	PullDownSelected    *int32   `json:",omitempty"`
	Expanded            bool     `json:",omitempty"`
	SpinValue           *float32 `json:",omitempty"`
	Draft               string   `json:",omitempty"`
	Focused             bool     `json:",omitempty"`
	Pressed             bool     `json:",omitempty"`
	Group               int32    `json:",omitempty"`
	Index               int32
	Icon                *SceneTexture `json:",omitempty"`
	IconBounds          *[4]float32   `json:",omitempty"`
	Bounds              [4]float32
	InScrollContent     bool
	ScrollViewport      [4]float32

	ButtonPopupType    int32
	HasButtonPopupType bool
	HasButton          bool
	ButtonID           int32
	Action             gfc.WidgetAction
	Selectable         bool
}

type formControl struct {
	node          nodeRef
	icon          nodeRef
	scrollContent nodeRef
	handle        uint64
	descriptor    FormBounds
	comboOrdinal  int
}

func (t *DialogTree) trackForm(node nodeRef, q gfc.PopupForm, kind, label string, index int32) {
	v := FormBounds{
		Serial: q.Serial, Header: q.Header, Kind: kind, Label: label, Index: index,
		ButtonPopupType: q.ButtonPopupType, HasButtonPopupType: q.HasButtonPopupType,
	}
	if kind == "Button" && index >= 0 && int64(index) < int64(len(q.Buttons)) {
		row := q.Buttons[index]
		v.HasButton, v.ButtonID, v.Action, v.Selectable = true, row.ID, row.Action, row.Selectable()
	}
	t.formControls = append(t.formControls, formControl{node: node, handle: q.Handle(), descriptor: v})
}

func (t *DialogTree) FormBounds() ([]FormBounds, error) {
	if t == nil {
		return nil, nil
	}
	if !t.alive() {
		return nil, errDialogTreeRetired
	}
	if t.popup != nil {
		return t.popup.FormBounds()
	}
	if e := t.window.check(); e != nil {
		return nil, e
	}
	out := make([]FormBounds, 0, len(t.formControls))
	for _, control := range t.formControls {
		v := control.descriptor
		var f C.x5_win_error
		if C.x5_control_rect(t.window.native, unsafe.Pointer(control.node), (*C.float)(unsafe.Pointer(&v.Bounds[0])), &f) == 0 {
			return nil, errors.New(C.GoString(&f.text[0]))
		}
		if control.icon != nil {
			s := scene{w: t.window}
			rect := s.observedRect(control.icon)
			if s.err != nil {
				return nil, s.err
			}
			icon := *v.Icon
			icon.Region = append([]uint32(nil), icon.Region...)
			v.Icon, v.IconBounds = &icon, &rect
		}
		if control.scrollContent != nil {
			s := scene{w: t.window}

			v.InScrollContent = s.integer(control.scrollContent, "is_ancestor_of", control.node) != 0
			if v.InScrollContent {
				v.ScrollViewport = s.observedRect(control.scrollContent)
			}
			if s.err != nil {
				return nil, s.err
			}
		}
		if v.Kind == "ListBox" {
			s := scene{w: t.window}
			v.Pressed = s.integer(control.node, "is_pressed") != 0
			v.Focused = s.integer(control.node, "has_focus") != 0
			if s.err != nil {
				return nil, s.err
			}
		}
		if v.Kind == "Edit" {
			v.Draft = t.drafts[control.handle][v.Index]
		}
		if v.Kind == "PullDown" {
			state := t.pulls[control.handle][v.Index][control.comboOrdinal]
			value, selected := state.value.ReturnValue(), state.value.Selected
			v.PullDownValue, v.PullDownSelected = &value, &selected
			if selected >= 0 && int64(selected) < int64(len(state.value.Items)) {
				v.Label = state.value.Items[selected].Text
			}
			if p := t.window.pullDown; p != nil && p.button != nil {
				v.Expanded = p.button.form == t && p.button.formKey == (formPullDownKey{control.handle, v.Serial, v.Index, control.comboOrdinal})
			}
		}
		if v.Kind == "SpinBox" {
			value := t.spins[control.handle][v.Index].value.Value
			v.SpinValue = &value
		}
		if v.Kind == "SpinEdit" {
			v.Draft = t.spins[control.handle][v.Index].draft
		}
		if v.Kind == "PullDown" || v.Kind == "Edit" || v.Kind == "Button" || v.Kind == "SpinEdit" || v.Kind == "SpinUp" || v.Kind == "SpinDown" || v.Kind == "SpinBox" {
			s := scene{w: t.window}
			v.Focused = s.integer(control.node, "has_focus") != 0
			if s.err != nil {
				return nil, s.err
			}
		}
		out = append(out, v)
	}
	return out, nil
}

type FormPanelBounds struct {
	Serial                 uint64
	Panel, Shield, Content [4]float32
}

func (t *DialogTree) FormPanelBounds() ([]FormPanelBounds, error) {
	if t == nil {
		return nil, nil
	}
	if !t.alive() {
		return nil, errDialogTreeRetired
	}
	if t.popup != nil {
		return t.popup.FormPanelBounds()
	}
	if e := t.window.check(); e != nil {
		return nil, e
	}
	s := scene{w: t.window}
	var out []FormPanelBounds
	for _, f := range t.formSurfaces {
		if f.popupSerial == 0 {
			continue
		}
		out = append(out, FormPanelBounds{Serial: f.popupSerial, Panel: s.observedRect(f.frame), Shield: s.observedRect(f.shield), Content: s.observedRect(f.content)})
	}
	return out, s.err
}
