package gfc

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
)

type Table struct {
	Columns, Rows  int32
	Sizing         TableSizing
	Selection      TableSelection
	Simple, Header bool
	tableHeaders
	GridFlags                       uint16
	ImageWidth, ImageHeight         int32
	FirstAppend                     bool
	SortEnabled, HasSort, Ascending bool
	SortColumn                      int32
	sortRevision, nextCell          uint64
	rowCuts                         []tableRowCut
	rowEdits                        []tableRowEdit
	Cells                           map[TablePosition]TableCell
}

type tableHeaders struct {
	headerCount int32
	Column      map[int32]TableColumn
}

type TableColumn struct {
	Heading         string
	Width           int32
	HasWidth, Right bool
}
type TablePosition struct{ Column, Row int32 }
type TableCellKind uint8

const (
	TableText TableCellKind = iota
	TableInt
	TableDate
	TableControl
	TableSimpleItem
)

type TableCell struct {
	Kind        TableCellKind
	ControlName string
	Control     uint64
	Text, Art   string
	Action      WidgetAction
	Justify     int32
	birth       uint64
}

func (t *tableHeaders) replaceHeader(index int32, title string, dataColumns int32, visible bool) (changed, layout bool) {
	count := max(int32(1), index+1)
	changed = count != t.headerCount
	t.headerCount = count
	affectsLayout := func(col int32, old TableColumn) bool {
		return col < dataColumns && (visible || old.HasWidth || old.Right)
	}
	for col, desc := range t.Column {
		if col >= count {
			delete(t.Column, col)
			changed = true
			layout = layout || affectsLayout(col, desc)
		}
	}
	if index >= 0 && index < count {
		desc := TableColumn{Heading: title}
		if old, ok := t.Column[index]; !ok || old != desc {
			if t.Column == nil {
				t.Column = make(map[int32]TableColumn)
			}
			t.Column[index] = desc
			changed = true
			layout = layout || affectsLayout(index, old)
		}
	}
	return changed, layout
}

func (t *Table) rightJustifySimple(col int32) (int32, bool) {
	from, to := col, col
	if col < 0 || col >= t.headerCount {
		from, to = 0, t.headerCount-1
	}
	old := t.Column[to]
	next := old
	next.Heading = t.Column[from].Heading
	next.Right = true
	if old == next {
		return to, false
	}
	t.Column[to] = next
	return to, true
}

func (t *Table) commitItems(items []string) error {
	if t.Rows == math.MaxInt32 || len(items) > math.MaxInt32 {
		return errors.New("committed table dimensions exceed the SDK integer range")
	}
	if t.Rows == 0 {
		t.Columns = int32(len(items))
	}
	for col, text := range items[:min(len(items), int(t.Columns))] {
		t.nextCell++
		t.Cells[TablePosition{int32(col), t.Rows}] = TableCell{Kind: TableSimpleItem, Text: text, birth: t.nextCell}
	}
	t.Rows++
	return nil
}

func (t *Table) contains(pos TablePosition) bool {
	return pos.Column >= 0 && pos.Column < t.Columns && pos.Row >= 0 && pos.Row < t.Rows
}

type tableRowCut struct {
	first int32
	birth uint64
}

func (t *Table) cutsThrough(row int32) int {
	return sort.Search(len(t.rowCuts), func(i int) bool { return t.rowCuts[i].first > row })
}

func (t *Table) rowBirth(row int32) uint64 {
	if n := t.cutsThrough(row); n > 0 {
		return t.rowCuts[n-1].birth
	}
	return 0
}

func (t *Table) sameCell(before *Table, pos TablePosition) bool {
	if t == nil || before == nil || t.Simple != before.Simple || t.sortRevision != before.sortRevision || !t.contains(pos) || !before.contains(pos) {
		return false
	}
	old, wasSet := before.Cells[pos]
	live, isSet := t.Cells[pos]
	if !wasSet && !isSet {
		return t.Simple && t.rowBirth(pos.Row) == before.rowBirth(pos.Row)
	}
	return wasSet && isSet && live == old && live.Kind != TableControl
}

func (t *Table) clone() *Table {
	c := *t
	c.Sizing.Weights = slices.Clone(t.Sizing.Weights)
	c.rowCuts = slices.Clone(t.rowCuts)
	c.rowEdits = slices.Clone(t.rowEdits)
	c.Selection.Ranges = maps.Clone(t.Selection.Ranges)
	c.Selection.EnsureRows = slices.Clone(t.Selection.EnsureRows)
	c.Column = maps.Clone(t.Column)
	c.Cells = maps.Clone(t.Cells)
	return &c
}

func (s *Screen) table(name string) *Table {
	if i, ok := s.named[name]; ok {
		return s.Widgets[i].Table
	}
	return nil
}

func (t *Table) Grid(verticalDefault, horizontalDefault bool) (vertical, horizontal bool) {
	return t.GridFlags&0x400 != 0 || t.GridFlags&0xc00 == 0 && verticalDefault,
		t.GridFlags&0x100 != 0 || t.GridFlags&0x300 == 0 && horizontalDefault
}

func (t *Table) setGrid(vertical, horizontal bool) bool {
	flags := uint16(0x800 | 0x200)
	if vertical {
		flags = flags&^0xc00 | 0x400
	}
	if horizontal {
		flags = flags&^0x300 | 0x100
	}
	changed := t.GridFlags != flags
	t.GridFlags = flags
	return changed
}

func (t *Table) update(method string, a []any) (int64, bool, error) {

	if (method == "appendTableRow" || method == "setTableColumnHeader") && (t == nil || t.Simple) {
		return 0, false, nil
	}
	if t == nil && (method == "setTableNumRows" || method == "enableSort") {
		return 0, false, nil
	}
	if t == nil {
		return 0, false, fmt.Errorf("%s requires an existing table %q", method, a[0])
	}
	switch method {
	case "enableSort":
		if t.SortEnabled {
			return 0, false, nil
		}
		t.SortEnabled = true
		return 0, true, nil
	case "appendTableRow":
		if t.FirstAppend {
			t.FirstAppend = false
		} else {
			if t.Rows == math.MaxInt32 {
				return 0, false, errors.New("table row count exceeds the SDK integer range")
			}
			t.Rows++
		}
		return int64(uint32(t.Rows - 1)), true, nil
	case "setTableNumRows":
		n := a[1].(int32)
		if n < 0 {
			return 0, false, errors.New("negative table row count")
		}
		if n == t.Rows {
			return 0, false, nil
		}
		if n < t.Rows {
			if t.Simple {
				t.nextCell++
				t.rowCuts = append(t.rowCuts[:t.cutsThrough(n-1)], tableRowCut{n, t.nextCell})
			}
			if n == 0 {
				t.rowEdits = nil
			} else {
				for i := len(t.rowEdits) - 1; i >= 0 && t.rowEdits[i].end > n; i-- {
					t.rowEdits[i].end = n
				}
			}
			t.Selection.trim(n)
			for p := range t.Cells {
				if p.Row >= n {
					delete(t.Cells, p)
				}
			}
		}
		t.Rows = n
		return 0, true, nil
	}
	col := a[1].(int32)
	switch method {
	case "setTableColumnHeader", "setTableColumnRightJustify":
		if col < 0 || col >= t.Columns {
			return 0, false, fmt.Errorf("table column %d outside %d", col, t.Columns)
		}
		prev := t.Column[col]
		next := prev
		if method == "setTableColumnHeader" {
			next.Heading, next.Width, next.HasWidth = a[2].(string), a[3].(int32), true
			if next.Width < 0 {
				return 0, false, errors.New("negative table column width")
			}
		} else {
			next.Right = true
		}
		if prev == next {
			return 0, false, nil
		}
		t.Column[col] = next
	case "setTableText", "setTableInt", "setTableDate":

		pos := TablePosition{col, a[2].(int32)}
		if !t.contains(pos) {
			return 0, false, nil
		}
		cell := TableCell{Text: a[3].(string), Art: a[4].(string), Action: WidgetAction{a[5].(int32), a[6].(int32), a[7].(int32)}, Justify: a[8].(int32)}
		switch method {
		case "setTableInt":
			cell.Kind = TableInt
		case "setTableDate":
			cell.Kind = TableDate
		}
		if previous, exists := t.Cells[pos]; exists && previous.Kind == cell.Kind {
			cell.birth = previous.birth
		} else {
			t.nextCell++
			cell.birth = t.nextCell
		}
		t.Cells[pos] = cell
	default:
		return 0, false, fmt.Errorf("unknown table mutation %s", method)
	}
	return 0, true, nil
}

var tableStyleNames = [...]string{"GFC_Control_StandardTable_Style", "Table_EmptyScroll_Style", "Table_AltEmptyScroll_Style", "Table_City_Style", "Table_EmptySelectInactive_Style", "Table_AltDefault_Style", "Table_StagingRoom_Style"}

func (o *Owner) setTableStyle(w *ScreenWidget) error {
	if o.lookupStyle == nil {
		return nil
	}
	if w.Style < 0 || int(w.Style) >= len(tableStyleNames) {
		return fmt.Errorf("unknown table factory style %d", w.Style)
	}
	name := tableStyleNames[w.Style]
	style, err := o.lookupStyle(name)
	if err != nil {
		return err
	}
	if style == nil {
		return fmt.Errorf("unresolved table factory style %s", name)
	}
	w.NamedStyle = *style
	return nil
}
