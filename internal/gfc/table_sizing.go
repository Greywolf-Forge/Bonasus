// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"math"
)

type TableColumnSizing uint8
type TableRowSizing uint8

const (
	TableColumnsIntrinsic TableColumnSizing = 0
	TableColumnsWeighted  TableColumnSizing = 4
	TableRowsTheme        TableRowSizing    = 0
	TableRowsFirstRow     TableRowSizing    = 1
)

type TableSizing struct {
	ColumnMode    TableColumnSizing
	RowMode       TableRowSizing
	PreferredRows int32
	Weights       []TableWeightedDimension
}

func (t *Table) WeightedColumnWidths(client int32) ([]int32, error) {
	if t == nil || t.Columns < 0 || client < 0 || t.Sizing.ColumnMode != TableColumnsWeighted {
		return nil, errors.New("table does not have a bound weighted column mode")
	}
	dimensions := t.Sizing.Weights
	if len(dimensions) == 0 {
		dimensions = make([]TableWeightedDimension, int(t.Columns))
		for i := range dimensions {
			dimensions[i] = TableWeightedDimension{1, 0, math.MaxInt32}
		}
	} else if int64(len(dimensions)) != int64(t.Columns) {
		return nil, errors.New("table weighted descriptors differ from physical columns")
	}
	return ResolveTableWeighted(client, dimensions)
}

func (t *Table) PreferredWidth(intrinsic int32) (int32, error) {
	if t == nil || t.Columns < 0 || t.Rows < 0 || intrinsic < 0 {
		return 0, errors.New("invalid table preferred width input")
	}
	if t.Rows == 0 || t.Columns == 0 {
		return 0, nil
	}
	switch t.Sizing.ColumnMode {
	case TableColumnsIntrinsic:
		return intrinsic, nil
	case TableColumnsWeighted:
		width := int64(t.Columns) * 30
		if width > math.MaxInt32 {
			return 0, errors.New("table preferred width exceeds source geometry")
		}
		return int32(width), nil
	default:
		return 0, errors.New("table column sizing mode is not bound")
	}
}

func (t *Table) RowExtents(stylePitch int32, itemHeight func(TablePosition) (int32, error)) (pitch, preferred int32, err error) {
	if t == nil || t.Rows < 0 || t.Columns < 0 || t.Sizing.PreferredRows < 0 {
		return 0, 0, errors.New("invalid table row sizing input")
	}
	if t.Rows == 0 || t.Columns == 0 {
		return 0, 0, nil
	}
	count := t.Sizing.PreferredRows
	if count == 0 {
		count = t.Rows
	}
	natural := int32(0)
	switch t.Sizing.RowMode {
	case TableRowsTheme:
		if stylePitch <= 0 {
			return 0, 0, errors.New("invalid theme table row pitch")
		}
		pitch, natural = stylePitch, stylePitch
	case TableRowsFirstRow:
		if t.Sizing.ColumnMode != TableColumnsWeighted {
			return 0, 0, errors.New("first-row preferred query requires the bound mode4 column profile")
		}
		if itemHeight == nil {
			return 0, 0, errors.New("missing actual table first-row query")
		}
		for column := int32(0); column < t.Columns; column++ {
			height, e := itemHeight(TablePosition{column, 0})
			if e != nil {
				return 0, 0, e
			}
			if height < 0 {
				return 0, 0, errors.New("negative table item preferred height")
			}
			if column == 0 {
				natural = height
			}
			pitch = max(pitch, height)
		}
	default:
		return 0, 0, errors.New("table row sizing mode is not bound")
	}
	extent := int64(natural) * int64(count)
	if t.Sizing.RowMode == TableRowsFirstRow && natural == 0 {

		extent = int64(pitch)
		for row := int32(1); row < min(count, t.Rows); row++ {
			rowHeight := int32(0)
			for column := int32(0); column < t.Columns; column++ {
				height, e := itemHeight(TablePosition{column, row})
				if e != nil {
					return 0, 0, e
				}
				if height < 0 {
					return 0, 0, errors.New("negative table item preferred height")
				}
				rowHeight = max(rowHeight, height)
			}
			extent += int64(rowHeight)
			if extent > math.MaxInt32 {
				return 0, 0, errors.New("table preferred row scan exceeds source geometry")
			}
		}
	}
	if extent > math.MaxInt32 || int64(pitch)*int64(t.Rows) > math.MaxInt32 {
		return 0, 0, errors.New("table row extent exceeds source geometry")
	}
	return pitch, int32(extent), nil
}
