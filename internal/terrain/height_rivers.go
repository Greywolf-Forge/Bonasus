package terrain

import (
	"fmt"
	"math/bits"
	"strings"
)

type RiverModel struct {
	Connections, Rotations, Delta, File string
	Texture                             int
	Border, BorderPacked                string
}

type RiverChoice struct {
	RequestedKey                  int
	Definition, Texture, Rotation int
	File, Border, BorderPacked    string
}
type riverTable struct {
	buckets [256][]RiverChoice
	first   *RiverChoice
}

func riverModels(rows []RiverModel) (*riverTable, error) {
	var t riverTable
	for id, m := range rows {
		var mask, turns, delta int
		for _, s := range strings.Fields(m.Connections) {
			k := map[string]int{"N": 1, "S": 2, "E": 4, "W": 8}[s]
			if k == 0 {
				return nil, fmt.Errorf("invalid RiverModel connection %q", s)
			}
			mask |= k
		}
		for _, s := range strings.Fields(m.Rotations) {
			k := map[string]int{"0": 1, "90": 2, "180": 4, "270": 8}[s]
			if k == 0 {
				return nil, fmt.Errorf("invalid RiverModel rotation %q", s)
			}
			turns |= k
		}
		switch strings.TrimSpace(m.Delta) {
		case "", "DELTA_NONE":
		case "DELTA_STRAIGHT":
			delta = 1
		case "DELTA_CLOCKWISE":
			delta = 2
		case "DELTA_COUNTER_CLOCKWISE":
			delta = 3
		default:
			return nil, fmt.Errorf("invalid RiverModel delta %q", m.Delta)
		}
		for q, orient := range [...]int{1, 3, 0, 2} {
			if turns&(1<<q) != 0 {
				k := (delta*4+orient)*16 + mask
				entry := RiverChoice{Definition: id, Texture: m.Texture, Rotation: q, File: strings.TrimSpace(m.File), Border: m.Border, BorderPacked: m.BorderPacked}
				t.buckets[k] = append(t.buckets[k], entry)

				if t.first == nil {
					t.first = &entry
				}
			}
			mask = (mask&1)<<2 | (mask&4)>>1 | (mask&2)<<2 | (mask&8)>>3
		}
	}
	return &t, nil
}
func artVariant(x, y, n int) int {
	state := (uint32(x)*7297+uint32(y)*2909)*0x343fd + 0x269ec3
	return int((state>>16)&0x7fff) % n
}
func riverKey(p, e, s, se *HeightPlot) int {
	north := func(q *HeightPlot) bool { return q != nil && q.NorthRiver }
	west := func(q *HeightPlot) bool { return q != nil && q.WestRiver }
	we := func(q *HeightPlot) int {
		if q == nil {
			return -1
		}
		return q.DirectionWE
	}
	ns := func(q *HeightPlot) int {
		if q == nil {
			return -1
		}
		return q.DirectionNS
	}
	mask, orient, last := 0, -1, 0
	for _, edge := range [...]struct {
		on                 bool
		dir, out, bit, rot int
	}{{north(p), we(p), 3, 8, 3}, {west(p), ns(p), 0, 1, 0}, {north(e), we(e), 1, 4, 2}, {west(s), ns(s), 2, 2, 1}} {
		if edge.on {
			mask |= edge.bit
			last = edge.rot
			if edge.dir == edge.out {
				orient = edge.rot
			}
		}
	}
	if mask == 0 {
		return 0
	}
	delta := 0
	if orient < 0 {
		if bits.OnesCount(uint(mask)) <= 2 {
			wet := func(q *HeightPlot) bool { return q == nil || q.Water }
			water := [...]bool{wet(e), wet(p), wet(s), wet(se)}
			var a int
			switch {
			case mask&2 != 0:
				a, orient = 0, 0
			case mask&8 != 0:
				a, orient = 3, 2
			case mask&1 != 0:
				a, orient = 2, 1
			default:
				a, orient = 1, 3
			}
			switch {
			case water[a] == water[(a+1)%4]:
				delta = 1
			case water[a]:
				delta = 2
			default:
				delta = 3
			}
		} else {
			orient = last
		}
	}
	return (delta*4+orient)*16 + mask
}
