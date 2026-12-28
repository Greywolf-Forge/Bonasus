// SPDX-License-Identifier: MIT
package gfc

import (
	"slices"

	"bonasusx5/internal/gfc/caption"
)

type TableSelection struct {
	Column, Row int32
	Active      bool
	Ranges      map[int32]struct{}
	Ensure      uint64
	EnsureRows  []int32
	batch       uint64
}

func (s *TableSelection) ensureVisible(serial, batch uint64) {
	if s.batch != batch {
		s.EnsureRows = nil
		s.batch = batch
	}
	s.Ensure = serial
	s.EnsureRows = append(s.EnsureRows, s.Row)
}

func (s *TableSelection) RevealOffset(rows int32, height, viewport, offset int) int {
	if rows <= 0 || height <= 0 {
		return 0
	}
	page := max(1, viewport/height)
	offset = min(max(0, offset), max(0, int(rows)-page)*height)
	for _, index := range s.EnsureRows {
		if index < 0 || index >= rows {
			continue
		}
		row := int(index)
		first := offset / height
		top := row * height
		if row < first || row == first && offset != top {
			offset = top
			continue
		}
		visible := max(1, (viewport+offset%height)/height)
		if row >= first+visible {
			offset = max(0, row+1-page) * height
		}
	}
	return offset
}

func (s *TableSelection) Selected(row int32) bool {
	if row < 0 {
		return false
	}
	_, ok := s.Ranges[row]
	return ok || s.Active && s.Row == row
}
func (s *TableSelection) selectRow(row int32, selected bool) {
	switch {
	case s.Row != row:
		if s.Active {
			if s.Ranges == nil {
				s.Ranges = make(map[int32]struct{})
			}
			s.Ranges[s.Row] = struct{}{}
		}
		s.Row, s.Active = row, selected
	case selected:
		if !s.Selected(row) {
			s.Active = true
		}
	case s.Active:
		s.Active = false
	default:
		delete(s.Ranges, row)
	}
}
func (s *TableSelection) plainClick(column, row int32) bool {
	changed := s.Row != row || s.Column != column || !s.Active || len(s.Ranges) != 0
	clear(s.Ranges)
	s.Column, s.Row, s.Active = column, row, true
	return changed
}
func (s *TableSelection) trim(rows int32) {
	if s.Row >= rows {
		s.Row = 0
		s.Active = false
	}
	for row := range s.Ranges {
		if row >= rows {
			delete(s.Ranges, row)
		}
	}
}
func (t *Table) plain(column, row int32) string {
	if t == nil || row < 0 || row >= t.Rows || column < 0 || column >= t.Columns {
		return ""
	}
	cell := t.Cells[TablePosition{column, row}]

	if cell.Kind == TableSimpleItem {
		return ""
	}
	_, plain := caption.Format(cell.Text, 0)
	return plain
}
func (t *Table) selectedNames(count, column int32) []string {
	if t == nil || count <= 0 {
		return nil
	}
	s := &t.Selection
	rows := make([]int32, 0, len(s.Ranges)+1)
	for row := range s.Ranges {
		if row < count && row < t.Rows {
			rows = append(rows, row)
		}
	}
	if _, exists := s.Ranges[s.Row]; !exists && s.Active && s.Row < count && s.Row < t.Rows {
		rows = append(rows, s.Row)
	}
	slices.Sort(rows)
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = t.plain(column, row)
	}
	return names
}
func tableIndex(v any) int32 {
	switch n := v.(type) {
	case int32:
		return n
	case uint32:
		return int32(n)
	case bool:
		if n {
			return 1
		}
	}
	return 0
}
func (o *Owner) TableText(handle uint64, args []any) (string, error) {
	var text string
	_, err := o.screenCall(handle, "getTableText", args, &text, nil)
	return text, err
}
func (o *Owner) BindTableCities(sync func([]string) error) { o.syncTableCities = sync }
