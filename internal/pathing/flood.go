package pathing

import (
	"errors"
	"math"
)

type Expand func(parent, current int, candidates []int32) (uint8, error)

func Flood(w, h, sx, sy int, wrapX, wrapY, cardinal bool, expand Expand) (int, error) {
	if w <= 0 || h <= 0 || w > math.MaxInt32/h || sx < 0 || sx >= w || sy < 0 || sy >= h || expand == nil {
		return 0, errors.New("invalid SDK flood geometry")
	}
	offsets := [...][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}, {1, 1}, {1, -1}, {-1, -1}, {-1, 1}}
	directions := len(offsets)
	if cardinal {
		directions = 4
	}
	type edge struct{ parent, current int32 }
	start := sy*w + sx
	seen := make([]uint64, (w*h+63)/64)
	mark := func(i int) { seen[i/64] |= 1 << uint(i%64) }
	pending := []edge{{-1, int32(start)}}
	mark(start)
	var neighbors [8]int32
	for head := 0; head < len(pending); head++ {
		cur := pending[head]
		index := int(cur.current)
		x, y := index%w, index/w
		n := 0
		for _, d := range offsets[:directions] {
			nx, ny := x+d[0], y+d[1]
			if wrapX {
				if nx < 0 {
					nx = w - 1
				} else if nx == w {
					nx = 0
				}
			}
			if wrapY {
				if ny < 0 {
					ny = h - 1
				} else if ny == h {
					ny = 0
				}
			}
			if nx < 0 || nx >= w || ny < 0 || ny >= h {
				continue
			}
			next := ny*w + nx
			if seen[next/64]&(1<<uint(next%64)) != 0 {
				continue
			}
			duplicate := false
			for _, prior := range neighbors[:n] {
				if prior == int32(next) {
					duplicate = true
					break
				}
			}
			if !duplicate {
				neighbors[n] = int32(next)
				n++
			}
		}
		valid, err := expand(int(cur.parent), index, neighbors[:n])
		if err != nil {
			return head, err
		}
		for j, id := range neighbors[:n] {
			if valid&(1<<uint(j)) != 0 {
				mark(int(id))
				pending = append(pending, edge{cur.current, id})
			}
		}
	}
	return len(pending), nil
}
