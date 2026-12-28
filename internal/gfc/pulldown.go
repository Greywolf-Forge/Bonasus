package gfc

import (
	"errors"
	"slices"
)

type PullDownItem struct {
	Text       string
	Type, Data int32
}
type PullDown struct {
	Items    []PullDownItem
	Selected int32
}

func (o *Owner) newPullDown() (ScreenWidget, error) {
	if o.lookupStyle == nil {
		return ScreenWidget{}, errors.New("screen dropdown needs an active theme")
	}
	style, err := o.lookupStyle("GFC_Control_StandardComboBox_Style")
	if err != nil {
		return ScreenWidget{}, err
	}
	if style == nil {
		return ScreenWidget{}, errors.New("no standard combo style in active theme")
	}
	height, err := style.ComboHeight()
	if err != nil {
		return ScreenWidget{}, err
	}
	return ScreenWidget{Kind: "PullDown", Rect: Rect{Height: height}, NamedStyle: *style, PullDown: &PullDown{Selected: -1}}, nil
}
func (s *Screen) pullDown(name string) *PullDown {
	if i, ok := s.named[name]; ok {
		return s.Widgets[i].PullDown
	}
	return nil
}
func (d *PullDown) add(item PullDownItem, selected bool) {
	d.Items = append(d.Items, item)

	if selected || len(d.Items) == 1 {
		d.Selected = int32(len(d.Items) - 1)
	}
}
func (d *PullDown) at(ordinal int32) (PullDownItem, bool) {
	if d == nil || ordinal < 0 || int64(ordinal) >= int64(len(d.Items)) {
		return PullDownItem{}, false
	}
	return d.Items[ordinal], true
}
func (d *PullDown) lookup(method string, a []any) int64 {
	if d == nil {
		return -1
	}
	if method == "getSelectedPullDownID" {
		return int64(d.Selected)
	}
	item, ok := d.at(a[1].(int32))
	if !ok {
		return -1
	}
	if method == "getPullDownType" {
		return int64(item.Type)
	}
	return int64(item.Data)
}

func (d *PullDown) Clone() *PullDown {
	if d == nil {
		return nil
	}
	return &PullDown{Items: slices.Clone(d.Items), Selected: d.Selected}
}
func (d *PullDown) Equal(other *PullDown) bool {
	if d == nil || other == nil {
		return d == other
	}
	return d.Selected == other.Selected && slices.Equal(d.Items, other.Items)
}

func (d *PullDown) ReturnValue() int32 {
	if item, ok := d.at(d.Selected); ok {
		return item.Data
	}
	return -1
}
func (d *PullDown) HasValue(value int32) bool {
	if d == nil {
		return false
	}
	if len(d.Items) == 0 {
		return value == -1
	}
	return slices.ContainsFunc(d.Items, func(item PullDownItem) bool { return item.Data == value })
}
