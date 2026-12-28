// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"math"
)

type TableScrollPosition struct {
	Offset, FirstRow, RowOrigin int32
}

type TableScrollRows struct {
	Heights []int32
	Client  int32
	Uniform bool
}

type TableScrollRange struct {
	Minimum, Maximum, Full, Line, Page, LastRow int32
}

type tableScrollModel struct {
	rows   TableScrollRows
	extent TableScrollRange
}

func (r TableScrollRows) tail(amount, count int32) (row, origin int32) {
	if amount <= r.Client {
		return 0, 0
	}
	accumulated := int32(0)
	row = count - 1
	for ; row >= 0; row-- {
		h := r.Heights[row]
		amount -= h
		accumulated += h
		if accumulated >= r.Client {
			if accumulated != r.Client && row != count-1 {
				amount += h
				row++
			}
			break
		}
	}
	return row, amount
}

func (r TableScrollRows) model() (tableScrollModel, error) {
	if r.Client < 0 || uint64(len(r.Heights)) > math.MaxInt32 {
		return tableScrollModel{}, errors.New("Table Scroll layout exceeds signed source coordinates")
	}
	total := int64(0)
	for _, h := range r.Heights {
		if h <= 0 || r.Uniform && h != r.Heights[0] {
			return tableScrollModel{}, errors.New("Table Scroll requires positive actual row heights and a consistent provider flag")
		}
		total += int64(h)
		if total > math.MaxInt32 {
			return tableScrollModel{}, errors.New("Table Scroll extent exceeds signed source coordinates")
		}
	}
	last, maximum := r.tail(int32(total), int32(len(r.Heights)))
	if last < 0 || maximum < 0 {
		return tableScrollModel{}, errors.New("Table Scroll trailing range is outside the ordinary profile")
	}
	return tableScrollModel{r, TableScrollRange{0, maximum, int32(total) - 1, 1, r.Client, last}}, nil
}

func (r TableScrollRows) Range() (TableScrollRange, error) {
	m, err := r.model()
	return m.extent, err
}

func (m tableScrollModel) prefix(row int32) int32 {
	total := int32(0)
	for i := int32(0); i < row; i++ {
		total += m.rows.Heights[i]
	}
	return total
}

func (m tableScrollModel) rowAt(value int32, nearest bool) int32 {
	count := int32(len(m.rows.Heights))
	if count == 0 {
		return 0
	}
	if m.rows.Uniform {
		h := m.rows.Heights[0]
		v := int64(value)
		if nearest {
			v += int64(h / 2)
		}
		return min(count-1, int32(v/int64(h)))
	}
	start := int32(0)
	for i, h := range m.rows.Heights {
		if value <= start+h {
			row := int32(i)
			if nearest && value > start+h/2 || !nearest && value == start+h {
				row++
			}
			return min(row, count-1)
		}
		start += h
	}
	return count - 1
}

func (m tableScrollModel) valid(p TableScrollPosition) bool {
	if p.Offset < 0 || p.Offset > m.extent.Maximum || p.RowOrigin < 0 || p.RowOrigin > p.Offset {
		return false
	}
	if len(m.rows.Heights) == 0 {
		return p == (TableScrollPosition{})
	}

	if p.FirstRow < -1 || p.FirstRow >= int32(len(m.rows.Heights)) {
		return false
	}
	if p.Offset-p.RowOrigin >= m.rows.Heights[max(0, p.FirstRow)] {
		return false
	}
	return p.Offset != 0 || p.FirstRow == 0 && p.RowOrigin == 0
}

func (r TableScrollRows) ValidatePosition(p TableScrollPosition) error {
	m, err := r.model()
	if err != nil {
		return err
	}
	if !m.valid(p) {
		return errors.New("Table Scroll position is outside the retained source layout")
	}
	return nil
}

func (m tableScrollModel) checked(p TableScrollPosition) (TableScrollPosition, error) {
	if !m.valid(p) {
		return TableScrollPosition{}, errors.New("Table Scroll operation reached an unsupported source position")
	}
	return p, nil
}

func (m tableScrollModel) normalized(offset int32) TableScrollPosition {
	row := m.rowAt(offset, false)
	return TableScrollPosition{offset, row, m.prefix(row)}
}

func (m tableScrollModel) visible(p TableScrollPosition) int32 {
	i, count := max(0, p.FirstRow), int32(len(m.rows.Heights))
	y, rows := int64(p.RowOrigin)-int64(p.Offset), int32(0)
	for y < int64(m.rows.Client) && i < count {
		y += int64(m.rows.Heights[i])
		i++
		rows++
	}
	if y > int64(m.rows.Client) {
		rows--
	}
	return max(1, rows)
}

func (r TableScrollRows) FromRange(before TableScrollPosition, raw int32) (TableScrollPosition, error) {
	m, err := r.model()
	if err != nil {
		return TableScrollPosition{}, err
	}
	if !m.valid(before) || raw < 0 || raw > m.extent.Maximum {
		return TableScrollPosition{}, errors.New("Table Scroll Range notification is outside its actual range")
	}
	row := m.rowAt(raw, true)
	origin := m.prefix(row)
	return m.checked(TableScrollPosition{origin, row, origin})
}

func (r TableScrollRows) Command(before TableScrollPosition, command uint32, wheelRows int32) (TableScrollCommand, error) {
	m, err := r.model()
	if err != nil {
		return TableScrollCommand{}, err
	}
	if !m.valid(before) || (command != 1 && command != 2 && command != 5 && command != 6 && command != 9 && command != 10) {
		return TableScrollCommand{}, errors.New("Table Scroll command or retained position is outside the ordinary profile")
	}
	if len(r.Heights) == 0 {
		return TableScrollCommand{Position: before}, nil
	}
	done := func(p TableScrollPosition) (TableScrollCommand, error) {
		p, err := m.checked(p)
		return TableScrollCommand{Position: p, SyncRange: err == nil}, err
	}
	count := int32(len(r.Heights))
	switch command {
	case 9:
		if before.FirstRow < 1 {
			return TableScrollCommand{Position: before}, nil
		}
		row, origin := r.tail(before.Offset-1, before.FirstRow)
		return done(TableScrollPosition{origin, row, origin})
	case 10:
		if before.FirstRow == m.extent.LastRow {
			return TableScrollCommand{Position: before}, nil
		}
		row := int32(min(int64(m.extent.LastRow), int64(before.FirstRow)+int64(m.visible(before))))
		origin := m.prefix(row)
		return done(TableScrollPosition{origin, row, origin})
	}
	backward := command == 1 || command == 5
	if backward && before.Offset == 0 || !backward && before.Offset == m.extent.Maximum {
		return TableScrollCommand{Position: before}, nil
	}
	amount := int32(0)
	switch command {
	case 5:
		if before.FirstRow <= 0 {
			return done(m.normalized(0))
		}
		amount = r.Heights[before.FirstRow-1]
	case 6:
		amount = r.Heights[max(0, before.FirstRow)]
	default:

		first := max(0, before.FirstRow)
		bottom := int32(min(int64(count-1), int64(first)+int64(m.visible(before))+1))
		available := max(1, bottom-first-1)
		steps := int32(1)
		if wheelRows > 1 {
			steps = min(wheelRows, available)
		}
		if backward {
			if before.FirstRow <= 0 {
				return done(m.normalized(0))
			}
			steps = min(steps, before.FirstRow)
			for n := int32(0); n < steps; n++ {
				amount += r.Heights[before.FirstRow-1-n]
			}
		} else {
			if int64(count) < int64(steps)+int64(bottom) {
				steps = count - bottom
			}
			for n := int32(0); n < steps; n++ {
				amount += r.Heights[first+n]
			}
		}
	}
	moved := int64(before.Offset) + int64(amount)
	if backward {
		moved = int64(before.Offset) - int64(amount)
	}
	if moved > math.MaxInt32 {
		return TableScrollCommand{}, errors.New("Table Scroll step exceeds signed source coordinates")
	}
	offset := int32(min(int64(m.extent.Maximum), max(int64(0), moved)))
	return done(m.normalized(offset))
}

func (r TableScrollRows) AtOffset(offset int32) (TableScrollPosition, error) {
	m, err := r.model()
	if err != nil {
		return TableScrollPosition{}, err
	}
	if offset < 0 || offset > m.extent.Maximum {
		return TableScrollPosition{}, errors.New("Table Scroll direct offset is outside its actual range")
	}
	return m.checked(m.normalized(offset))
}

type TableScrollCommand struct {
	Position  TableScrollPosition
	SyncRange bool
}

func (r TableScrollRows) Step(before TableScrollPosition, command uint32, wheelRows int32) (TableScrollPosition, error) {
	out, err := r.Command(before, command, wheelRows)
	return out.Position, err
}
