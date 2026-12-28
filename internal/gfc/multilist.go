package gfc

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"bonasusx5/internal/gfc/theme"
)

type MultiList struct {
	ScrollRequest                          uint64
	ResetScroll                            bool
	Count, ItemWidth, ItemHeight, Selected int32
	current                                int32
	rows                                   map[int32][]MultiItem
}
type CellAddress struct{ Row, Ordinal int32 }
type MultiItem struct {
	Art                          string
	Action                       WidgetAction
	Option, Disabled, Pulse      bool
	birth                        uint64
	pulseSerial, pulseTrueSerial uint64
}
type CellPlacement struct {
	Address CellAddress
	Item    MultiItem
	Rect    Rect
	Bounds  Rect
}

func (o *Owner) newMultiList(s *Screen, method string, a []any) (w ScreenWidget, found bool, err error) {
	w.Kind = "MultiList"
	start := 6
	if method == "attachMultiListControlGFC" {
		w.Parent, w.Name, w.Help = a[0].(string), a[1].(string), a[2].(string)
		pos, ok := s.named[w.Parent]
		if !ok || s.Widgets[pos].Kind != "Panel" {
			return w, false, nil
		}
		w.AutoPlaced = true
		start = 3
	} else {
		if method == "addMultiListControlGFCAt" {

			w.Parent = a[0].(string)
			a = a[1:]
		}
		w.Name, w.Help = a[0].(string), a[1].(string)
		w.Rect = Rect{a[2].(int32), a[3].(int32), a[4].(int32), a[5].(int32)}
	}
	count, width, height := a[start].(int32), a[start+1].(int32), a[start+2].(int32)
	if count < 0 || width <= 0 || height <= 0 || int64(width)+2 > math.MaxInt32 || int64(height)+2 > math.MaxInt32 {
		return w, false, errors.New("invalid multi-list rows or cell dimensions")
	}
	w.Style = a[start+3].(int32)
	w.Multi = &MultiList{Count: count, current: count, ItemWidth: width, ItemHeight: height, rows: make(map[int32][]MultiItem)}
	err = o.applyNamedStyle(&w.NamedStyle, "SF_CtrlTheme_Civ4_Control_Table_AltEmptyScroll_Style")
	return w, true, err
}

func (m *MultiList) CurrentLists() int32 { return m.current }

func (m *MultiList) clone() *MultiList {
	if m == nil {
		return nil
	}
	v := *m
	v.rows = maps.Clone(m.rows)
	for row, items := range v.rows {
		v.rows[row] = slices.Clone(items)
	}
	return &v
}
func (m *MultiList) item(cell CellAddress) (*MultiItem, bool) {
	if m == nil || cell.Ordinal < 0 {
		return nil, false
	}
	row := m.rows[cell.Row]
	if int64(cell.Ordinal) >= int64(len(row)) {
		return nil, false
	}
	return &row[cell.Ordinal], true
}

func (m *MultiList) Columns(width int32) int32 {
	var longest int64
	for _, row := range m.rows {
		longest = max(longest, int64(len(row)))
	}
	return fixedCellColumns(longest, int64(width), int64(m.ItemWidth)+2)
}

func fixedCellColumns(longest, width, pitch int64) int32 {
	return int32(min(longest, max(1, width/pitch)))
}

func (s *BrushSection) Wrap(width, pitch int32) (columns, rows int32) {
	longest := int64(0)
	for _, list := range s.Lists {
		longest = max(longest, int64(len(list.Items)))
	}
	if longest == 0 {
		return 0, 0
	}
	columns = fixedCellColumns(longest, int64(width), int64(pitch))
	for _, list := range s.Lists {
		rows += (int32(len(list.Items)) + columns - 1) / columns
	}
	return columns, rows
}

func (s *BrushSection) Preferred() (columns, rows int32) {
	count := int32(0)
	for _, list := range s.Lists {
		count += int32(len(list.Items))
	}
	return min(count+1, 10), count/10 + 1
}

func (m *MultiList) Preferred(columns int32) ([2]int, error) {
	x := int64(columns) * (int64(m.ItemWidth) + 2)
	y := int64(m.current) * (int64(m.ItemHeight) + 2)
	if columns < 0 || x > math.MaxInt32 || y > math.MaxInt32 {
		return [2]int{}, errors.New("multi-list preferred extent exceeds native coordinates")
	}
	return [2]int{int(x), int(y)}, nil
}

func (m *MultiList) Layout(width int32) (items []CellPlacement, height, offset int32, err error) {
	pitchX, pitchY := int64(m.ItemWidth)+2, int64(m.ItemHeight)+2
	columns := int64(m.Columns(width))
	if columns == 0 {
		height := int64(m.current) * pitchY
		if height > math.MaxInt32 {
			return nil, 0, 0, errors.New("multi-list content exceeds native height")
		}
		return nil, int32(height), 0, nil
	}
	extra, selectedExtra := int64(0), int64(0)
	for _, row := range slices.Sorted(maps.Keys(m.rows)) {
		entries := m.rows[row]
		start := int64(row) + extra
		for j, item := range entries {
			x := (int64(j)%columns)*pitchX + 1
			y := (start+int64(j)/columns)*pitchY + 1
			if y > math.MaxInt32 || x > math.MaxInt32 {
				return nil, 0, 0, errors.New("multi-list cell exceeds native coordinates")
			}
			items = append(items, CellPlacement{Address: CellAddress{row, int32(j)}, Item: item, Rect: Rect{int32(x), int32(y), m.ItemWidth, m.ItemHeight}, Bounds: Rect{int32(x - 1), int32(y - 1), int32(pitchX), int32(pitchY)}})
		}
		if len(entries) > 0 {
			extra += (int64(len(entries)) - 1) / columns
		}
		if row < m.Selected {
			selectedExtra = extra
		}
	}
	rows := int64(m.current) + extra
	if rows > math.MaxInt32/pitchY {
		return nil, 0, 0, errors.New("multi-list content exceeds native height")
	}
	return items, int32(rows * pitchY), int32((int64(m.Selected) + selectedExtra) * pitchY), nil
}

func (s *Screen) updateList(method, name string, args []any) (bool, error) {
	pos, found := s.named[name]
	if !found {
		return false, nil
	}
	m := s.Widgets[pos].Multi
	if m == nil {
		return false, nil
	}
	switch method {
	case "clearMultiList":
		if m.current == 0 {
			return false, nil
		}
		clear(m.rows)
		m.current, m.Selected, m.ResetScroll = 0, 0, true
		s.serial++
		m.ScrollRequest = s.serial
	case "selectMultiList":
		row := args[1].(int32)
		if row < 0 || row >= m.current || m.Columns(0) == 0 {
			return false, nil
		}
		s.serial++
		m.ScrollRequest = s.serial
		m.Selected, m.ResetScroll = row, false
	case "appendMultiListButton":
		row := args[2].(int32)

		if row < 0 || row >= m.current {
			if m.current == math.MaxInt32 {
				return false, errors.New("multi-list storage exceeds native indices")
			}
			row = m.current
			m.current++
		}
		if int64(len(m.rows[row])) >= math.MaxInt32 {
			return false, fmt.Errorf("multi-list item ordinal outside active control %q", name)
		}
		s.serial++
		item := MultiItem{Art: args[1].(string), Action: WidgetAction{args[3].(int32), args[4].(int32), args[5].(int32)}, Option: args[6].(bool), birth: s.serial}
		m.rows[row] = append(m.rows[row], item)
	case "disableMultiListButton", "enableMultiListPulse":
		i := 1
		if method == "enableMultiListPulse" {
			i = 2
		}
		at := CellAddress{args[i].(int32), args[i+1].(int32)}
		item, ok := m.item(at)

		if !ok || item.Disabled {
			return false, nil
		}
		if method == "disableMultiListButton" {
			item.Disabled = true
			item.Art = args[3].(string)
		} else {
			if item.pulseSerial == math.MaxUint64 {
				return false, errors.New("multi-list pulse serial exhausted")
			}
			item.pulseSerial++
			item.Pulse = args[1].(bool)
			if item.Pulse {
				item.pulseTrueSerial = item.pulseSerial
			}
		}
	}
	return true, nil
}

func (m MultiItem) Birth() uint64 { return m.birth }

type MultiItemState struct {
	Screen, Allocation, Birth    uint64
	ImageWidth                   int32
	Disabled, Pulse              bool
	PulseSerial, PulseTrueSerial uint64
	Style                        theme.Style
}

func (f *Frame) MultiItemStates() []MultiItemState {
	if f == nil {
		return nil
	}
	var out []MultiItemState
	for _, id := range slices.Sorted(maps.Keys(f.screens)) {
		s := f.screens[id]
		for _, w := range s.Widgets {
			if w.Multi == nil {
				continue
			}
			for _, row := range slices.Sorted(maps.Keys(w.Multi.rows)) {
				for _, item := range w.Multi.rows[row] {
					out = append(out, MultiItemState{Screen: s.Handle(), Allocation: w.Allocation(), Birth: item.birth, ImageWidth: w.Multi.ItemWidth, Disabled: item.Disabled, Pulse: item.Pulse, PulseSerial: item.pulseSerial, PulseTrueSerial: item.pulseTrueSerial, Style: w.NamedStyle})
				}
			}
		}
	}
	return out
}
