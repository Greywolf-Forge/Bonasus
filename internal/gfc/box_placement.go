// SPDX-License-Identifier: MIT
package gfc

import (
	"fmt"
	"slices"
)

func AllocateBoxAxisMode(rows []BoxMeasure, available int32, alignment uint32) ([]int32, int32, error) {
	if alignment > 6 {
		return nil, 0, fmt.Errorf("unresolved GFC Box alignment %d", alignment)
	}
	if alignment != 5 && alignment != 6 {
		out, extent, err := allocateBoxAxis(rows, available)
		if err != nil {
			return nil, 0, err
		}
		reported, err := checkedBoxInt(extent)
		return out, reported, err
	}
	if available < 0 {
		return nil, 0, fmt.Errorf("negative GFC available extent")
	}
	out := make([]int32, len(rows))
	if len(rows) == 0 {
		return out, 0, nil
	}
	var sum int64
	var largest int32
	for i, v := range rows {
		if v.Minimum < 0 {
			return nil, 0, fmt.Errorf("negative GFC minimum for child %d", i)
		}
		out[i] = v.Minimum
		sum += int64(v.Minimum)
		largest = max(largest, v.Minimum)
	}
	reported, err := checkedBoxInt(sum)
	if err != nil {
		return nil, 0, err
	}
	threshold := int64(available) / int64(len(rows))
	if alignment == 6 && threshold <= int64(largest) {
		for i := range out {
			out[i] = largest
		}
		return out, reported, nil
	}
	if int64(available) <= sum {
		return out, reported, nil
	}
	if threshold < int64(largest) {
		minima := slices.Clone(out)
		slices.Sort(minima)
		left, count := int64(available), int64(len(rows))
		for i := len(minima) - 1; i >= 0 && int64(minima[i]) > threshold; i-- {
			left -= int64(minima[i])
			count--
			if count == 0 {
				return nil, 0, fmt.Errorf("GFC even allocation exhausted its children")
			}
			threshold = left / count
		}
	}
	var allocated int64
	for i, v := range out {
		out[i] = max(v, int32(threshold))
		allocated += int64(out[i])
	}
	remainder := int64(available) - allocated

	for i := 0; remainder > 0 && i < len(out); i++ {
		v, e := checkedBoxInt(int64(out[i]) + 1)
		if e != nil {
			return nil, 0, e
		}
		out[i] = v
		remainder--
	}
	if remainder != 0 {
		return nil, 0, fmt.Errorf("GFC even allocation remainder %d", remainder)
	}
	return out, available, nil
}

type BoxPlacement struct {
	Index                 int
	Allocation, Rectangle Rect
}

type BoxPlacementResult struct {
	Interior       Rect
	Children       []BoxPlacement
	ReportedExtent int32
}

func PlaceLayoutSize(flags uint32, query LayoutSizeQuery, allocation Rect) (Rect, error) {
	if allocation.Width < 0 || allocation.Height < 0 || query == nil {
		return Rect{}, fmt.Errorf("invalid GFC layout allocation")
	}
	var end [2]int32
	for a, axis := range [][2]int32{{allocation.X, allocation.Width}, {allocation.Y, allocation.Height}} {
		var err error
		end[a], err = checkedBoxInt(int64(axis[0]) + int64(axis[1]) - 1)
		if err != nil {
			return Rect{}, err
		}
	}
	minimum, err := query(BoxMinimum)
	if err != nil {
		return Rect{}, err
	}
	preferred, err := query(BoxPreferred)
	if err != nil {
		return Rect{}, err
	}
	start := [2]int32{allocation.X, allocation.Y}
	offered := [2]int32{allocation.Width, allocation.Height}
	var size [2]int32
	for a := range 2 {
		align := flags >> uint(4*a) & 0xf
		size[a] = min(preferred[a], offered[a])
		if align >= 4 && align <= 6 {
			size[a] = max(size[a], offered[a])
		}
		size[a] = max(size[a], minimum[a])
		if preferred[a] < offered[a] {
			switch align {
			case 2:

				start[a], err = checkedBoxInt(int64(end[a]) - int64(size[a]))
				if err == nil {
					start[a], err = checkedBoxInt(int64(start[a]) + 1)
				}
			case 3:
				start[a], err = checkedBoxInt(int64(start[a]) + int64(offered[a])/2 - int64(size[a])/2)
			}
			if err != nil {
				return Rect{}, err
			}
		}
		if size[a] < 0 {
			return Rect{}, fmt.Errorf("negative GFC placed extent")
		}
		if _, err = checkedBoxInt(int64(start[a]) + int64(size[a]) - 1); err != nil {
			return Rect{}, err
		}
	}
	return Rect{X: start[0], Y: start[1], Width: size[0], Height: size[1]}, nil
}

func PlaceBoxChildren(policy BoxSizePolicy, effective uint32, children []BoxSizeChild, requested Rect) (BoxPlacementResult, error) {
	var out BoxPlacementResult
	if requested.Width < 0 || requested.Height < 0 {
		return out, fmt.Errorf("negative GFC Box allocation")
	}
	query := func(q BoxSizeQuery) ([2]int32, error) {
		return ResolveLayoutSize(effective, q, func(raw BoxSizeQuery) ([2]int32, error) { return QueryBoxSize(policy, children, raw) })
	}
	minimum, err := query(BoxMinimum)
	if err != nil {
		return out, err
	}
	start := [2]int32{requested.X, requested.Y}
	size := [2]int32{requested.Width, requested.Height}
	for a := range 2 {
		end, e := checkedBoxInt(int64(start[a]) + int64(size[a]) - 1)
		if e != nil {
			return out, e
		}
		margin, e := checkedBoxInt(int64(policy.Margin[a]) + int64(policy.Margin[a+2]))
		if e != nil {
			return out, e
		}
		floor, e := checkedBoxInt(int64(minimum[a]) - int64(margin))
		if e != nil {
			return out, e
		}
		floor = max(0, floor)
		start[a], e = checkedBoxInt(int64(start[a]) + int64(policy.Margin[a]))
		if e != nil {
			return out, e
		}
		end, e = checkedBoxInt(int64(end) - int64(policy.Margin[a+2]))
		if e != nil {
			return out, e
		}
		size[a], e = checkedBoxInt(int64(end) - int64(start[a]))
		if e != nil {
			return out, e
		}
		size[a], e = checkedBoxInt(int64(size[a]) + 1)
		if e != nil {
			return out, e
		}
		size[a] = max(size[a], floor)
		if _, e = checkedBoxInt(int64(start[a]) + int64(size[a]) - 1); e != nil {
			return out, e
		}
	}
	out.Interior = Rect{X: start[0], Y: start[1], Width: size[0], Height: size[1]}
	axis := 1
	if policy.Horizontal {
		axis = 0
	}
	align := policy.Flags >> uint(axis*4) & 0xf
	expands := func(flags uint32) bool {
		a := flags >> uint(axis*4) & 0xf
		return a >= 4 && a <= 6 || flags&(0x80000<<uint(axis*4)) != 0
	}
	anyExpands := false
	for _, c := range children {
		if (c.Visible || c.Flags&0x80000000 != 0) && expands(c.Flags) {
			anyExpands = true
		}
	}
	indices := make([]int, 0, len(children))
	measures := make([]BoxMeasure, 0, len(children))
	for i, c := range children {
		if !c.Visible && c.Flags&0x80000000 == 0 {
			continue
		}
		if c.Query == nil {
			return out, fmt.Errorf("GFC child %d has no query", i)
		}
		lo, e := c.Query(BoxMinimum)
		if e != nil {
			return out, e
		}
		pref, e := c.Query(BoxPreferred)
		if e != nil {
			return out, e
		}
		hi, e := c.Query(BoxMaximum)
		if e != nil {
			return out, e
		}
		indices = append(indices, i)
		measures = append(measures, BoxMeasure{Minimum: lo[axis], Preferred: pref[axis], Maximum: hi[axis], Weight: c.Weight[axis], Expand: align == 4 && !anyExpands || expands(c.Flags)})
	}
	if len(indices) == 0 {
		return out, nil
	}
	gaps, err := checkedBoxInt(int64(len(indices)-1) * int64(policy.Spacing))
	if err != nil {
		return out, err
	}
	end, err := checkedBoxInt(int64(start[axis]) + int64(size[axis]) - 1)
	if err != nil {
		return out, err
	}
	var available int32
	if policy.Horizontal {
		available, err = checkedBoxInt(int64(end) - int64(gaps))
		if err != nil {
			return out, err
		}
		available, err = checkedBoxInt(int64(available) - int64(start[axis]))
	} else {
		available, err = checkedBoxInt(int64(end) - int64(start[axis]))
		if err != nil {
			return out, err
		}
		available, err = checkedBoxInt(int64(available) - int64(gaps))
	}
	if err != nil {
		return out, err
	}
	available, err = checkedBoxInt(int64(available) + 1)
	if err != nil {
		return out, err
	}
	allocated, reported, err := AllocateBoxAxisMode(measures, available, align)
	if err != nil {
		return out, err
	}
	out.ReportedExtent = reported
	cursor := start[axis]
	for ordinal, index := range indices {
		cell := out.Interior
		if axis == 0 {
			cell.X, cell.Width = cursor, allocated[ordinal]
		} else {
			cell.Y, cell.Height = cursor, allocated[ordinal]
		}
		rect, e := PlaceLayoutSize(children[index].Flags, children[index].Query, cell)
		if e != nil {
			return out, e
		}
		out.Children = append(out.Children, BoxPlacement{Index: index, Allocation: cell, Rectangle: rect})
		step, e := checkedBoxInt(int64(allocated[ordinal]) + int64(policy.Spacing))
		if e != nil {
			return out, e
		}
		cursor, e = checkedBoxInt(int64(cursor) + int64(step))
		if e != nil {
			return out, e
		}
	}
	return out, nil
}
