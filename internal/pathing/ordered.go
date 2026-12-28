package pathing

import (
	"container/heap"
	"errors"
	"math"
)

type Change uint8

const (
	Initial Change = iota
	OpenImproved
	ClosedImproved
	ParentImproved
	New
)

type PathCallbacks interface {
	Destination() (bool, error)
	Estimate(node int) (int, error)

	Edge(parent, child int, validate bool) (int, error)
	Link(parent, child int, change Change, g, h int) error
	Close(node int) error
}

const (
	unseen uint8 = iota
	open
	closed
)

type pathNode struct {
	g, h     int
	rank     int64
	adjacent [8]int32
	children int
	state    uint8
	stack    bool
}
type candidate struct {
	node int
	f    int
	rank int64
}
type frontier []candidate

func (f frontier) Len() int { return len(f) }
func (f frontier) Less(i, j int) bool {
	return f[i].f < f[j].f || f[i].f == f[j].f && f[i].rank < f[j].rank
}
func (f frontier) Swap(i, j int) { f[i], f[j] = f[j], f[i] }
func (f *frontier) Push(v any)   { *f = append(*f, v.(candidate)) }
func (f *frontier) Pop() any     { n := len(*f) - 1; v := (*f)[n]; *f = (*f)[:n]; return v }

type Ordered struct {
	nodes       []pathNode
	touched     []int
	queue       frontier
	front, back int64
}

func (s *Ordered) reset(n int) {
	if len(s.nodes) != n {
		s.nodes = make([]pathNode, n)
	} else {
		for _, i := range s.touched {
			s.nodes[i] = pathNode{}
		}
	}
	s.queue = s.queue[:0]
	s.touched = s.touched[:0]
	s.front, s.back = 0, 0
}
func (s *Ordered) enqueue(i int, fresh bool) error {
	n := &s.nodes[i]
	if n.g < 0 || n.h < 0 || n.g > math.MaxInt32-n.h {
		return errors.New("path priority exceeds SDK range")
	}
	if fresh {
		if s.front == math.MinInt64 {
			return errors.New("path sequence overflow")
		}
		s.front--
		n.rank = s.front
	} else {
		if s.back == math.MaxInt64 {
			return errors.New("path sequence overflow")
		}
		s.back++
		n.rank = s.back
	}
	heap.Push(&s.queue, candidate{i, n.g + n.h, n.rank})
	return nil
}
func (s *Ordered) link(cb PathCallbacks, parent, child int, reason Change, g int) error {
	n := &s.nodes[child]
	if n.state == unseen {
		h, e := cb.Estimate(child)
		if e != nil {
			return e
		}
		n.h = h
		n.state = open
		s.touched = append(s.touched, child)
	}
	n.g = g
	if n.h < 0 || n.g > math.MaxInt32-n.h {
		return errors.New("path priority exceeds SDK range")
	}
	if n.state == open {
		if e := s.enqueue(child, reason == Initial || reason == New); e != nil {
			return e
		}
	}
	return cb.Link(parent, child, reason, n.g, n.h)
}

func (s *Ordered) improveChildren(cb PathCallbacks, root int) error {
	stack := []int{root}
	s.nodes[root].stack = true
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n := &s.nodes[p]
		n.stack = false
		for _, childID := range n.adjacent[:n.children] {
			child := int(childID)
			cost, e := cb.Edge(p, child, false)
			if e != nil {
				return e
			}
			if cost <= 0 || cost > math.MaxInt32-n.g {
				return errors.New("invalid retained path cost")
			}
			g := n.g + cost
			if g >= s.nodes[child].g {
				continue
			}
			if e = s.link(cb, p, child, ParentImproved, g); e != nil {
				return e
			}
			if !s.nodes[child].stack {
				s.nodes[child].stack = true
				stack = append(stack, child)
			}
		}
	}
	return nil
}
func (s *Ordered) expand(cb PathCallbacks, parent, child int) error {
	p, n := &s.nodes[parent], &s.nodes[child]
	cost, e := cb.Edge(parent, child, true)
	if e != nil {
		return e
	}
	if cost < 0 {
		return nil
	}
	if cost == 0 || cost > math.MaxInt32-p.g {
		return errors.New("invalid SDK edge cost")
	}
	if p.children == len(p.adjacent) {
		return errors.New("repeated expansion of closed path node")
	}
	p.adjacent[p.children] = int32(child)
	p.children++
	g := p.g + cost
	if n.state != unseen && g >= n.g {
		return nil
	}
	reason := New
	switch n.state {
	case open:
		reason = OpenImproved
	case closed:
		reason = ClosedImproved
	}
	if e = s.link(cb, parent, child, reason, g); e != nil {
		return e
	}
	if reason == ClosedImproved {
		return s.improveChildren(cb, child)
	}
	return nil
}
func (s *Ordered) Search(w, h, start, goal int, wx, wy, cardinal, keep bool, cb PathCallbacks) (bool, error) {
	if w < 1 || h < 1 || w > math.MaxInt32/h || start < 0 || start >= w*h || goal < 0 || goal >= w*h || cb == nil {
		return false, errors.New("invalid ordered search")
	}
	if !keep || len(s.nodes) != w*h {
		s.reset(w * h)
		if err := s.link(cb, -1, start, Initial, 0); err != nil {
			return false, err
		}
	}
	valid, err := cb.Destination()
	if err != nil || !valid {
		return false, err
	}
	if s.nodes[goal].state == closed {
		return true, nil
	}
	offsets := [8][2]int{{-1, 0}, {0, -1}, {1, 0}, {0, 1}, {-1, 1}, {-1, -1}, {1, -1}, {1, 1}}
	dirs := 8
	if cardinal {
		dirs = 4
	}
	for len(s.queue) > 0 {
		item := heap.Pop(&s.queue).(candidate)
		n := &s.nodes[item.node]
		if n.state != open || n.rank != item.rank {
			continue
		}
		n.state = closed
		if e := cb.Close(item.node); e != nil {
			return false, e
		}
		x, y := item.node%w, item.node/w
		for _, d := range offsets[:dirs] {
			nx, ny := x+d[0], y+d[1]
			if wx {
				if nx < 0 {
					nx = w - 1
				} else if nx == w {
					nx = 0
				}
			}
			if wy {
				if ny < 0 {
					ny = h - 1
				} else if ny == h {
					ny = 0
				}
			}
			if nx < 0 || ny < 0 || nx >= w || ny >= h {
				continue
			}
			if e := s.expand(cb, item.node, ny*w+nx); e != nil {
				return false, e
			}
		}
		if item.node == goal {
			return true, nil
		}
	}
	return false, nil
}
