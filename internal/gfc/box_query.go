// SPDX-License-Identifier: MIT
package gfc

import (
	"fmt"
	"math"
)

type BoxSizeQuery uint8

const (
	BoxPreferred BoxSizeQuery = 1
	BoxMinimum   BoxSizeQuery = 2
	BoxMaximum   BoxSizeQuery = 4
)

type LayoutSizeQuery func(BoxSizeQuery) ([2]int32, error)

type BoxSizePolicy struct {
	Horizontal bool
	Flags      uint32
	Fixed      [2]int32
	Spacing    int32
	Margin     [4]int32
}

type BoxSizeChild struct {
	Weight  [2]uint8
	Flags   uint32
	Visible bool
	Query   LayoutSizeQuery
}

func (q BoxSizeQuery) valid() bool {
	return q == BoxPreferred || q == BoxMinimum || q == BoxMaximum
}

func ResolveLayoutSize(flags uint32, q BoxSizeQuery, raw LayoutSizeQuery) ([2]int32, error) {
	if !q.valid() || raw == nil {
		return [2]int32{}, fmt.Errorf("invalid GFC layout size query %d", q)
	}
	preferred := flags & 0x440000
	if q != BoxMinimum || preferred == 0 {
		return raw(q)
	}
	if preferred == 0x440000 {
		return raw(BoxPreferred)
	}
	size, err := raw(BoxMinimum)
	if err != nil {
		return [2]int32{}, err
	}
	other, err := raw(BoxPreferred)
	if err != nil {
		return [2]int32{}, err
	}
	if preferred&0x40000 != 0 {
		size[0] = other[0]
	}
	if preferred&0x400000 != 0 {
		size[1] = other[1]
	}
	return size, nil
}

func checkedBoxInt(v int64) (int32, error) {
	if v < math.MinInt32 || v > math.MaxInt32 {
		return 0, fmt.Errorf("GFC Box query intermediate is outside int32: %d", v)
	}
	return int32(v), nil
}

func addBoxQuery(a, b int32) (int32, error) {
	v := int64(a) + int64(b)
	if v < math.MinInt32 {
		return 0, fmt.Errorf("GFC Box query negative overflow")
	}
	if v < 0 || v > math.MaxInt32 {
		return math.MaxInt32, nil
	}
	return int32(v), nil
}

func QueryBoxSize(b BoxSizePolicy, children []BoxSizeChild, q BoxSizeQuery) ([2]int32, error) {
	var out [2]int32
	if !q.valid() {
		return out, fmt.Errorf("invalid GFC Box query %d", q)
	}
	if uint64(len(children)) > math.MaxUint32 {
		return out, fmt.Errorf("GFC Box child count exceeds source uint32")
	}
	if q == BoxMaximum {
		if b.Flags&0x80000 != 0 {
			out[0] = math.MaxInt32
		}
		if b.Flags&0x800000 != 0 {
			out[1] = math.MaxInt32
		}
		if b.Flags&0x880000 == 0x880000 {
			return out, nil
		}
	}
	if b.Flags&0xff0000 == 0x110000 {
		return b.Fixed, nil
	}
	axis := 1
	if b.Horizontal {
		axis = 0
	}
	cross := 1 - axis
	even := b.Flags&0xf0 == 0x50
	if b.Horizontal {
		even = b.Flags&0xf == 5
	}

	equal := b.Horizontal && b.Flags&0xf == 6
	var count int64
	var largest int32
	for i, child := range children {
		if !child.Visible && child.Flags&0x80000000 == 0 {
			continue
		}
		if child.Query == nil {
			return [2]int32{}, fmt.Errorf("GFC Box child %d has no size query", i)
		}
		size, err := child.Query(q)
		if err != nil {
			return [2]int32{}, fmt.Errorf("GFC Box child %d: %w", i, err)
		}
		out[axis], err = addBoxQuery(out[axis], size[axis])
		if err != nil {
			return [2]int32{}, err
		}
		out[cross] = max(out[cross], size[cross])
		largest = max(largest, size[axis])
		count++
	}
	var err error
	if q != BoxMaximum && (equal || (even && q == BoxPreferred)) {
		out[axis], err = checkedBoxInt(int64(largest) * count)
		if err != nil {
			return [2]int32{}, err
		}
	}
	if count > 1 {
		gap, e := checkedBoxInt((count - 1) * int64(b.Spacing))
		if e != nil {
			return [2]int32{}, e
		}
		out[axis], err = addBoxQuery(out[axis], gap)
		if err != nil {
			return [2]int32{}, err
		}
		if gap < 0 {
			out[axis] = math.MaxInt32
		}
	}
	for a := range 2 {
		margin, e := checkedBoxInt(int64(b.Margin[a]) + int64(b.Margin[a+2]))
		if e != nil {
			return [2]int32{}, e
		}
		out[a], err = addBoxQuery(out[a], margin)
		if err != nil {
			return [2]int32{}, err
		}
		shift := uint(a * 4)
		expands := b.Flags&(0x80000<<shift) != 0 && q != BoxMinimum
		if b.Flags&(0x10000<<shift) != 0 && !expands {
			out[a] = b.Fixed[a]
		}
	}
	return out, nil
}
