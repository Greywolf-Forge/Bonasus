package pathing

import (
	"errors"
	"math"
)

type ListCallbacks interface {
	Insert(parent, node, previous, next, depth int) error
	Pop(node, closedHead int) error
	Accept(parent, node int) (bool, error)
}

func TraverseLists(w, h, start int, wx, wy bool, cb ListCallbacks) error {
	if w < 1 || h < 1 || w > math.MaxInt32/h || start < 0 || start >= w*h || cb == nil {
		return errors.New("invalid list flood geometry")
	}
	seen := make([]bool, w*h)
	seen[start] = true
	if err := cb.Insert(-1, start, -1, -1, 0); err != nil {
		return err
	}
	layer, next := []int{start}, []int(nil)
	closed, depth := -1, 0
	dirs := [8][2]int{{-1, 0}, {0, -1}, {1, 0}, {0, 1}, {-1, 1}, {-1, -1}, {1, -1}, {1, 1}}
	for len(layer) > 0 {
		for i := len(layer) - 1; i >= 0; i-- {
			p := layer[i]
			if err := cb.Pop(p, closed); err != nil {
				return err
			}
			closed = p
			for _, d := range dirs {
				x, y := p%w+d[0], p/w+d[1]
				if wx {
					if x < 0 {
						x = w - 1
					} else if x == w {
						x = 0
					}
				}
				if wy {
					if y < 0 {
						y = h - 1
					} else if y == h {
						y = 0
					}
				}
				if x < 0 || y < 0 || x >= w || y >= h {
					continue
				}
				n := y*w + x
				ok, e := cb.Accept(p, n)
				if e != nil {
					return e
				}
				if !ok || seen[n] {
					continue
				}
				before, after := -1, -1
				if i > 0 {
					before = layer[0]
				}
				if len(next) > 0 {
					after = next[len(next)-1]
				}
				if e = cb.Insert(p, n, before, after, depth+1); e != nil {
					return e
				}
				seen[n] = true
				next = append(next, n)
			}
		}
		layer, next = next, layer[:0]
		depth++
	}
	return nil
}
