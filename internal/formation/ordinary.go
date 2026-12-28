package formation

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/pc24"
)

type Entry struct{ X, Y, Radius, Facing, Variance float32 }
type Template struct {
	ID      int
	Type    string
	Events  []int
	Entries []Entry
}
type Catalog []Template

type Generator struct {
	RandomFloat func() (float32, error)
	PlotSize    func() (float32, error)
}

const Generated = -1

func (c Catalog) Select(name string, event, count int, source Generator) (*Template, error) {
	if c == nil || count < 0 || event < -1 {
		return nil, fmt.Errorf("invalid formation request for %q event %d with %d figures", name, event, count)
	}
	for _, key := range []string{name, "FORMATION_TYPE_DEFAULT"} {
		for i := range c {
			v := &c[i]
			if len(v.Entries) != count || !strings.EqualFold(v.Type, key) {
				continue
			}
			for _, e := range v.Events {
				if e == event {
					return v, nil
				}
			}
		}
	}
	return source.generate(name, event, count)
}

func (g Generator) generate(name string, event, count int) (*Template, error) {
	if g.RandomFloat == nil || g.PlotSize == nil {
		return nil, fmt.Errorf("missing formation generator for %q event %d with %d figures", name, event, count)
	}
	axis := func() (float32, error) {
		u, err := g.RandomFloat()
		if err != nil {
			return 0, err
		}
		if !finite(u) || u < 0 || u > 1 {
			return 0, errors.New("invalid formation ASync draw")
		}
		return float32(u+u-1) * 0.8, nil
	}
	row := &Template{ID: Generated, Entries: make([]Entry, count)}
	for i := range row.Entries {
		x, err := axis()
		if err != nil {
			return nil, err
		}
		y, err := axis()
		if err != nil {
			return nil, err
		}
		size, err := g.PlotSize()
		if err != nil {
			return nil, err
		}
		if !finite(size) || size <= 0 {
			return nil, errors.New("invalid formation plot size")
		}
		row.Entries[i] = Entry{X: x, Y: y, Radius: size * 0.2, Facing: pi, Variance: pi / 4}
	}
	return row, nil
}

func Groups(size int, required []int, single bool, draw func([]float32) error) ([]int, error) {
	var words []float32
	return groupsWithReceiver(size, required, single, func(index, remaining int) (float32, error) {
		if draw == nil {
			return 0, errors.New("mesh selection requires the active ASync random stream")
		}
		if words == nil {
			words = make([]float32, remaining)
			if err := draw(words); err != nil {
				return 0, err
			}
		}
		word := words[index]
		return word, nil
	}, nil)
}

func GroupsWithReceiver(size int, required []int, single bool, draw func() (float32, error), receive func(int) error) ([]int, error) {
	if draw == nil || receive == nil {
		return nil, errors.New("live mesh assignment requires its source query and constructor")
	}
	return groupsWithReceiver(size, required, single, func(_, _ int) (float32, error) { return draw() }, receive)
}
func groupsWithReceiver(size int, required []int, single bool, draw func(int, int) (float32, error), receive func(int) error) ([]int, error) {
	return GroupsWithQueries(size, len(required), single, func(group int) (int, error) { return required[group], nil }, draw, receive)
}

func GroupsWithQueries(size, groupCount int, single bool, required func(int) (int, error), draw func(int, int) (float32, error), receive func(int) error) ([]int, error) {
	if size <= 0 || groupCount <= 0 || required == nil {
		return nil, errors.New("ordinary body has no source group members")
	}
	if single {
		size = 1
	}
	var out []int
	emit := func(group int) error {
		out = append(out, group)
		if receive != nil {
			return receive(group)
		}
		return nil
	}
	for group := 0; group < groupCount; group++ {
		count, err := required(group)
		if err != nil {
			return out, err
		}
		if count < 0 {
			return out, errors.New("negative source mesh group requirement")
		}
		take := min(count, size-len(out))
		for range take {
			if err := emit(group); err != nil {
				return out, err
			}
		}
		if len(out) == size {
			break
		}
	}
	missing := size - len(out)
	if missing > 0 && draw == nil {
		return out, errors.New("unassigned mesh members require actual ASync draws")
	}
	for index := 0; index < missing; index++ {
		word, err := draw(index, missing)
		if err != nil {
			return out, err
		}
		if !finite(word) || word < 0 || word > 1 {
			return out, errors.New("invalid ASync mesh selection draw")
		}
		group := int(pc24.Mul(float64(groupCount-1), float64(word)))
		if err := emit(group); err != nil {
			return out, err
		}
	}
	return out, nil
}

type Placement struct {
	Origin                           [3]float32
	PlotSize, South, Facing, Spacing float32
	SelectionIndex, SelectionCount   int
}
type Figure struct {
	MeshGroup int
	Point     [3]float32
	Yaw       float32
}
type Draw [3]float32

func rot(a, x, y float32) (float32, float32) {
	s, c := math.Sincos(float64(a))
	sn, cs := float64(float32(s)), float64(float32(c))
	return float32(cs*float64(x) + sn*float64(y)), float32(-sn*float64(x) + cs*float64(y))
}
func distance(a, b [3]float32) float32 {
	x, y, z := float64(a[0])-float64(b[0]), float64(a[1])-float64(b[1]), float64(a[2])-float64(b[2])
	return float32(math.Sqrt((y*y + z*z) + x*x))
}
func finite(x float32) bool { return !math.IsInf(float64(x), 0) && !math.IsNaN(float64(x)) }

const pi = float32(math.Pi)
const tau = float32(2 * math.Pi)

func Layout(src *Template, p Placement, groups []int, draws []Draw, previous []Figure, idle bool, slotOrder []int) ([]Figure, error) {
	n := len(groups)
	if src == nil || n == 0 || n != len(src.Entries) || n != len(draws) || n != len(previous) || slotOrder != nil && n != len(slotOrder) || p.PlotSize <= 0 || !finite(p.PlotSize) {
		return nil, errors.New("incomplete ordinary formation placement")
	}
	delta := p.South - p.Facing
	var ox, oy float32
	if p.SelectionCount > 1 && p.SelectionIndex >= 0 && p.SelectionIndex < p.SelectionCount {
		a := float32(float64(p.SelectionIndex) * float64(tau) / float64(p.SelectionCount))
		ox, oy = rot(a, 0, p.Spacing)
		ratio := float64(p.PlotSize*3) / float64(n+1)
		ox, oy = float32(float64(ox)*ratio), float32(float64(oy)*ratio)
	}
	order := make([]int, n)
	targets := make([]Figure, n)
	for i, e := range src.Entries {
		d := draws[i]
		if !finite(e.X) || !finite(e.Y) || !finite(e.Radius) || e.Radius < 0 || !finite(e.Facing) || !finite(e.Variance) || e.Variance < 0 {
			return nil, errors.New("invalid source formation entry")
		}
		for _, f := range d {
			if !finite(f) || f < 0 || f > 1 {
				return nil, errors.New("invalid original ASync draw")
			}
		}
		x, y := rot(-delta, (e.X*(p.PlotSize/2))+ox, float32(float64(e.Y)*(float64(p.PlotSize)/2)+float64(oy)))
		x, y = x+p.Origin[0], y+p.Origin[1]
		rad := float32((float64(d[0]) * float64(e.Radius)) * float64(float32(0.1)))
		dx, dy := rot(d[1]*tau, rad, 0)
		yaw := float32(((float64(d[2])-0.5)*float64(e.Variance) + float64(pi-e.Facing)) + float64(delta))
		targets[i] = Figure{Point: [3]float32{x + dx, y + dy, p.Origin[2]}, Yaw: yaw}
		order[i] = i
	}
	for pass := 0; pass < n; pass++ {
		swapped := false
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				a, b := previous[order[i]].Point, previous[order[j]].Point
				x, y := targets[i].Point, targets[j].Point
				if max(distance(a, y), distance(b, x)) < max(distance(a, x), distance(b, y)) {
					order[i], order[j] = order[j], order[i]
					swapped = true
				}
			}
		}
		if !swapped {
			break
		}
	}
	copy(slotOrder, order)
	out := append([]Figure(nil), previous...)
	for i, t := range targets {
		j := order[i]
		old := previous[j]
		t.MeshGroup = groups[j]
		xy := float32(math.Hypot(float64(t.Point[0])-float64(old.Point[0]), float64(t.Point[1])-float64(old.Point[1])))
		diff := t.Yaw - old.Yaw
		turns, f := math.Modf(float64(diff) * float64(float32(1/(2*math.Pi))))
		if f > 0.5 {
			turns++
		} else if f < -0.5 {
			turns--
		}
		angle := float32(float64(diff) - turns*2*float64(pi))
		if !idle || xy >= p.PlotSize*0.1 || math.Abs(float64(angle)) >= float64(float32(math.Pi/6)) {
			out[j] = t
		}
	}
	return out, nil
}
