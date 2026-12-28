// SPDX-License-Identifier: MIT
package gfc

import "fmt"

type LayoutBoxParent struct{ Raw, Defaults uint32 }

func BoxLayoutDefaults(horizontal bool) uint32 {
	if horizontal {
		return 0x4011
	}
	return 0x0411
}

func DescriptorExpansion(raw, defaults uint32) uint32 {
	x, y := raw&0xf0000, raw&0xf00000
	if x == 0 {
		x = defaults & 0xf0000
	}
	if y == 0 {
		y = defaults & 0xf00000
	}
	if raw&0x01000000 != 0 {
		x &^= 0x80000
	}
	if raw&0x02000000 != 0 {
		y &^= 0x800000
	}
	return (x | y) & 0x880000
}

func BoxExpansion(raw, children uint32) uint32 {
	out := DescriptorExpansion(raw, 0)
	if raw&0xf0000 != 0x10000 && raw&0x01000000 == 0 {
		out |= children & 0x80000
	}
	if raw&0xf00000 != 0x100000 && raw&0x02000000 == 0 {
		out |= children & 0x800000
	}
	return out
}

func EffectiveLayoutFlags(raw, defaults, expansion, children uint32, parent *LayoutBoxParent) uint32 {
	x, y := raw&0xf, raw&0xf0
	if children&0x80000 != 0 && raw&0xf0000 != 0x10000 {
		x = 4
	}
	if children&0x800000 != 0 && raw&0xf00000 != 0x100000 {
		y = 0x40
	}
	if parent != nil {
		if x == 0 {
			x = parent.Raw >> 8 & 0xf
		}
		if x == 0 {
			x = parent.Defaults >> 8 & 0xf
		}
		if y == 0 {
			y = parent.Raw >> 8 & 0xf0
		}
		if y == 0 {
			y = parent.Defaults >> 8 & 0xf0
		}
	}
	if x == 0 {
		x = defaults & 0xf
		if expansion&0x80000 != 0 {
			x = 4
		}
	}
	if y == 0 {
		y = defaults & 0xf0
		if expansion&0x800000 != 0 {
			y = 0x40
		}
	}
	qx := ((raw & 0x70000) | expansion) & 0xf0000
	qy := ((raw & 0x700000) | expansion) & 0xf00000
	if qx == 0 {
		qx = raw & 0xf0000
	}
	if qy == 0 {
		qy = raw & 0xf00000
	}
	if qx == 0 {
		qx = defaults & 0xf0000
	}
	if qy == 0 {
		qy = defaults & 0xf00000
	}
	return (raw & 0xff00ff00) | qx | qy | x | y
}

var namedLayoutFlags = map[string][2]uint32{
	"LAYOUT_HDEFAULT": {0xf, 0}, "LAYOUT_LEFT": {0xf, 1},
	"LAYOUT_RIGHT": {0xf, 2}, "LAYOUT_HCENTER": {0xf, 3},
	"LAYOUT_HSTRETCH": {0xf, 4}, "LAYOUT_HEVENSTRETCH": {0xf, 5},
	"LAYOUT_HEVENSTRETCH_MAXMIN": {0xf, 6},
	"LAYOUT_VDEFAULT":            {0xf0, 0}, "LAYOUT_TOP": {0xf0, 0x10},
	"LAYOUT_BOTTOM": {0xf0, 0x20}, "LAYOUT_VCENTER": {0xf0, 0x30},
	"LAYOUT_VSTRETCH": {0xf0, 0x40}, "LAYOUT_VEVENSTRETCH": {0xf0, 0x50},
	"LAYOUT_VEVENSTRETCH_MAXMIN": {0xf0, 0x60},
	"LAYOUT_CHILD_HDEFAULT":      {0xf00, 0}, "LAYOUT_CHILD_LEFT": {0xf00, 0x100},
	"LAYOUT_CHILD_RIGHT": {0xf00, 0x200}, "LAYOUT_CHILD_HCENTER": {0xf00, 0x300},
	"LAYOUT_CHILD_HSTRETCH": {0xf00, 0x400}, "LAYOUT_CHILD_HEVENSTRETCH": {0xf00, 0x500},
	"LAYOUT_CHILD_HEVENSTRETCH_MAXMIN": {0xf00, 0x600},
	"LAYOUT_CHILD_VDEFAULT":            {0xf000, 0}, "LAYOUT_CHILD_TOP": {0xf000, 0x1000},
	"LAYOUT_CHILD_BOTTOM": {0xf000, 0x2000}, "LAYOUT_CHILD_VCENTER": {0xf000, 0x3000},
	"LAYOUT_CHILD_VSTRETCH": {0xf000, 0x4000}, "LAYOUT_CHILD_VEVENSTRETCH": {0xf000, 0x5000},
	"LAYOUT_CHILD_VEVENSTRETCH_MAXMIN": {0xf000, 0x6000},
	"LAYOUT_SIZE_HDEFAULT":             {0xf0000, 0}, "LAYOUT_SIZE_HFIXED": {0xf0000, 0x10000},
	"LAYOUT_SIZE_HMINIMUM": {0xf0000, 0x20000}, "LAYOUT_SIZE_HPREFERRED": {0xf0000, 0x40000},
	"LAYOUT_SIZE_HEXPANDING": {0xf0000, 0x80000}, "LAYOUT_SIZE_HPREFERREDEXPANDING": {0xf0000, 0xc0000},
	"LAYOUT_SIZE_HFIXEDEXPANDING": {0xf0000, 0x90000},
	"LAYOUT_SIZE_VDEFAULT":        {0xf00000, 0}, "LAYOUT_SIZE_VFIXED": {0xf00000, 0x100000},
	"LAYOUT_SIZE_VMINIMUM": {0xf00000, 0x200000}, "LAYOUT_SIZE_VPREFERRED": {0xf00000, 0x400000},
	"LAYOUT_SIZE_VEXPANDING": {0xf00000, 0x800000}, "LAYOUT_SIZE_VPREFERREDEXPANDING": {0xf00000, 0xc00000},
	"LAYOUT_SIZE_VFIXEDEXPANDING":   {0xf00000, 0x900000},
	"LAYOUT_SIZE_NO_HEXPAND_PARENT": {0x1000000, 0x1000000},
	"LAYOUT_SIZE_NO_VEXPAND_PARENT": {0x2000000, 0x2000000},
	"LAYOUT_SPACING_AUTO":           {0xc000000, 0}, "LAYOUT_SPACING_NONE": {0xc000000, 0x4000000},
	"LAYOUT_SPACING_FORM": {0xc000000, 0x8000000}, "LAYOUT_SPACING_INNERFORM": {0xc000000, 0xc000000},
	"LAYOUT_WHENHIDDEN": {0x80000000, 0x80000000},
}

func NamedLayoutFlags(names []string) (uint32, error) {
	var raw uint32
	for _, name := range names {
		flag, ok := namedLayoutFlags[name]
		if !ok {
			return 0, fmt.Errorf("unresolved GFC layout flag %q", name)
		}
		raw = (raw &^ flag[0]) | flag[1]
	}
	return raw, nil
}
