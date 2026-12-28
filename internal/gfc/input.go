package gfc

import (
	"errors"
	"fmt"
	"math"
	"time"
)

type Input struct {
	PrivateScene  *PrivateScenePointer `json:",omitempty"`
	SpinValue     float32              `json:",omitempty"`
	Link          *LinkAddress         `json:",omitempty"`
	Alternate     bool                 `json:",omitempty"`
	FormShown     *FormShown           `json:"-"`
	CancelForm    bool                 `json:",omitempty"`
	Minimap       *MinimapPointer      `json:",omitempty"`
	Pointer       PointerModifiers     `json:"-"`
	Key           *ScreenKey           `json:",omitempty"`
	MovieCause    MovieCause           `json:",omitempty"`
	posted        time.Time
	ControlSource *ControlSource            `json:"-"`
	Cell          *CellAddress              `json:",omitempty"`
	Text          string                    `json:",omitempty"`
	Choices       map[int]PopupChoiceAnswer `json:",omitempty"`
	CloseFromEdit *int32                    `json:",omitempty"`
	Edits         map[int32]string
	Spins         map[int32]int32
	PullDowns     map[int32]int32
	Frame         *Frame
	Dialog        uint64
	Control       int
	Value         int32

	Bounds Rect
}

type PointerModifiers struct {
	Present, Alt, Ctrl, Shift bool
}

type ScreenKey struct {
	Token                  string
	Down, Alt, Shift, Ctrl bool
}

type Invocation struct {
	NativeAction *NativeAction              `json:"-"`
	PrivateScene *PrivateScenePointerResult `json:",omitempty"`
	SpinValue    float32                    `json:",omitempty"`
	Screen       *ScreenEvent               `json:",omitempty"`
	Callback     Callback
	Section      bool `json:",omitempty"`
	PageChanged  bool `json:",omitempty"`
	Kind         string
	Text         string `json:",omitempty"`
	Value        int32
}

const TabWindowClose = math.MinInt32

func (d *Dialog) HasWindowClose() bool {
	return d != nil && d.Flags[0]
}

func (input Input) IsTabWindowClose() bool {
	return input.Control == TabWindowClose && input.Cell == nil && input.Frame != nil && input.Frame.dialogs[input.Dialog].HasWindowClose()
}

func (o *Owner) AcceptInput(input Input) (Invocation, error) {
	if !o.active || input.Frame == nil {
		return Invocation{}, errors.New("GFC input needs an active script transaction and a presented frame")
	}
	old, next, err := input.tabTarget(o.view.Load(), o.readDialog(input.Dialog))
	if err != nil {
		return Invocation{}, err
	}
	if input.IsTabWindowClose() {

		if next.Tool != nil {
			return Invocation{Kind: "WindowClose"}, o.ToolVisible(input.Dialog, false)
		}
		_, err = o.Invoke(input.Dialog, "enable", []any{false})
		return Invocation{Kind: "WindowClose"}, err
	}
	if input.IsTabWindowPlace() {
		return Invocation{Kind: "WindowPlace"}, o.placeWindow(input.Dialog, input.Bounds)
	}
	if input.IsTabWindowCollapse() {
		return Invocation{Kind: "WindowCollapse"}, o.collapseWindow(input.Dialog)
	}
	n := next.Nodes[input.Control]
	switch n.Kind {
	case "TabItem":
		if next.Tool != nil {
			return Invocation{}, errors.New("generic selection on tool palette")
		}
		var ordinal int32
		for _, page := range next.Nodes[:input.Control] {
			if page.Kind == "TabItem" {
				ordinal++
			}
		}
		changed := next.ActiveTab != ordinal
		return Invocation{Kind: "TabItem", Value: ordinal, PageChanged: changed}, o.setTabPage(input.Dialog, ordinal, input.ControlSource, false)
	case "ListBox":
		if input.Value < 0 || int(input.Value) >= len(n.Items) {
			return Invocation{}, fmt.Errorf("%w: invalid ListBox ordinal", ErrRetiredScreenInput)
		}
		return Invocation{Callback: n.Action, Kind: n.Kind, Value: input.Value, Text: n.Items[input.Value]}, nil
	case "Button":
		kind := n.Kind
		if n.Section {
			kind = "SectionButton"
		}
		return Invocation{Callback: n.Action, NativeAction: n.NativeAction, Kind: kind}, nil
	case "Edit":
		d, e := o.edit(input.Dialog)
		if e != nil {
			return Invocation{}, e
		}
		d.Nodes[input.Control].Text = input.Text
		o.recordPaint(PaintTarget{Owner: input.Dialog, Index: input.Control}, input.ControlSource)
		return Invocation{Callback: n.Action, NativeAction: n.NativeAction, Kind: n.Kind, Text: input.Text}, nil
	case "RadioButton":
		if input.Value != 1 {
			return Invocation{}, errors.New("GFC radio input must select its member")
		}
		d, e := o.edit(input.Dialog)
		if e != nil {
			return Invocation{}, e
		}

		d.selectRadio(input.Control, old.Nodes[input.Control].RadioChoice)
		o.paintRadio(input.Dialog, d, input.Control, input.ControlSource)
		return Invocation{Callback: n.Action, NativeAction: n.NativeAction, Kind: n.Kind, Section: n.Section, Value: 1}, nil
	case "CheckBox":
		if input.Value != 0 && input.Value != 1 {
			return Invocation{}, errors.New("GFC checkbox needs zero or one")
		}
	case "DropDown":
		if input.Value < 0 || int(input.Value) >= len(n.Items) || int(input.Value) >= len(old.Nodes[input.Control].Items) || n.Items[input.Value] != old.Nodes[input.Control].Items[input.Value] {
			return Invocation{}, errors.New("GFC dropdown row is no longer available")
		}
	case "Spinner":
		if n.Spin == nil || !(input.SpinValue >= n.Spin.Minimum && input.SpinValue <= n.Spin.Maximum) {
			return Invocation{}, errors.New("spinner input outside active range")
		}
		d, e := o.edit(input.Dialog)
		if e != nil {
			return Invocation{}, e
		}
		d.Nodes[input.Control].Spin.Value = input.SpinValue
		o.recordPaint(PaintTarget{Owner: input.Dialog, Index: input.Control}, input.ControlSource)
		return Invocation{Callback: n.Action, NativeAction: n.NativeAction, Kind: n.Kind, Section: n.Section, SpinValue: input.SpinValue}, nil
	case "HSlider", "VSlider":
		if input.Value < n.Minimum || input.Value > n.Maximum {
			return Invocation{}, errors.New("GFC slider input outside active range")
		}
	default:
		return Invocation{}, fmt.Errorf("GFC input contract unavailable for %s", n.Kind)
	}
	d, err := o.edit(input.Dialog)
	if err != nil {
		return Invocation{}, err
	}
	d.Nodes[input.Control].Value = input.Value
	if retainedTabValue(n.Kind) {
		o.recordPaint(PaintTarget{Owner: input.Dialog, Index: input.Control}, input.ControlSource)
	} else {
		o.rebuildTabs()
	}
	return Invocation{Callback: n.Action, NativeAction: n.NativeAction, Kind: n.Kind, Section: n.Section, Value: input.Value}, nil
}

func (input Input) tabTarget(current *Frame, next *Dialog) (*Dialog, *Dialog, error) {
	old := input.Frame.dialogs[input.Dialog]

	if old == nil || !input.windowOnly() && (input.Control < 0 || input.Control >= len(old.Nodes)) {
		return nil, nil, errors.New("GFC input target was not present in its source frame")
	}
	if current == nil || input.Frame.source != current.source || next == nil {
		return nil, nil, fmt.Errorf("%w: GFC input refers to a retired dialog or control", ErrRetiredScreenInput)
	}
	if !old.enabled() || !next.enabled() {
		return nil, nil, fmt.Errorf("%w: disabled Tab input", ErrRetiredScreenInput)
	}
	if input.IsTabWindowClose() {
		if !next.HasWindowClose() || old.rootHideGeneration != next.rootHideGeneration {
			return nil, nil, fmt.Errorf("%w: Tab Window close receiver changed", ErrRetiredScreenInput)
		}
		return old, next, nil
	}
	if input.IsTabWindowPlace() {
		return old, next, nil
	}
	if input.IsTabWindowCollapse() {
		if !next.HasWindowCollapse() || old.Tool.Collapsed != next.Tool.Collapsed {
			return nil, nil, fmt.Errorf("%w: Tab Window collapse receiver changed", ErrRetiredScreenInput)
		}
		return old, next, nil
	}

	kind := old.Nodes[input.Control].Kind
	sourceButton := kind == "ListBox" || kind == "Button" || kind == "CheckBox" || kind == "RadioButton"
	if sourceButton && old.rootHideGeneration != next.rootHideGeneration {
		return nil, nil, fmt.Errorf("%w: Tab root hid the button receiver", ErrRetiredScreenInput)
	}
	for i := input.Control; i >= 0; i = old.Nodes[i].Parent {
		if i >= len(next.Nodes) {
			return nil, nil, fmt.Errorf("%w: GFC input target has been removed", ErrRetiredScreenInput)
		}
		a, b := old.Nodes[i], next.Nodes[i]
		if sourceButton && a.Kind == "TabItem" && old.pageHideGeneration != next.pageHideGeneration {
			return nil, nil, fmt.Errorf("%w: Tab page hid the button receiver", ErrRetiredScreenInput)
		}
		if i == input.Control && a.Kind != "TabItem" && (a.Disabled || b.Disabled || a.inputGeneration != b.inputGeneration) {
			return nil, nil, fmt.Errorf("%w: disabled or replaced Tab input receiver", ErrRetiredScreenInput)
		}
		if a.Kind != b.Kind || a.Name != b.Name || a.Parent != b.Parent || a.Action != b.Action || a.NativeAction != b.NativeAction {
			return nil, nil, fmt.Errorf("%w: GFC input target changed since presentation", ErrRetiredScreenInput)
		}
	}
	return old, next, nil
}
