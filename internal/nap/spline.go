package nap

import (
	"errors"
	"sort"
	"strings"
)

func (r *Rig) palette(master string) (map[string]int, error) {
	records := r.geometry.Walk.Records
	search := func(roots []int, stop string, catalog map[string]int) int {
		stack := append([]int(nil), roots...)
		seen := make([]bool, len(records))
		for len(stack) > 0 {
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if n < 0 || seen[n] {
				continue
			}
			seen[n] = true
			obj := &records[n]
			if obj.Local == nil {
				continue
			}
			if stop != "" && obj.Name == stop {
				return n
			}
			if obj.Name != "" && catalog != nil {
				if _, ok := catalog[obj.Name]; !ok {
					catalog[obj.Name] = n
				}
			}
			for i := len(obj.References) - 1; i >= 0; i-- {
				ref := obj.References[i]
				if ref.Value >= 0 && strings.HasPrefix(ref.Role, "child[") {
					stack = append(stack, int(ref.Value))
				}
			}
		}
		return -1
	}
	var roots []int
	for i := len(r.geometry.Walk.Roots) - 1; i >= 0; i-- {
		roots = append(roots, int(r.geometry.Walk.Roots[i].Value))
	}
	n := search(roots, master, nil)
	if n < 0 {
		return nil, errors.New("KFM master absent from selected NIF")
	}
	mapped := map[string]int{}
	search([]int{n}, "", mapped)
	return mapped, nil
}

type splineBasis struct {
	count       int
	start, stop float32
}

type splineTrack struct {
	splineBasis
	channels [3][]float32
}

type splineChannel struct {
	splineBasis
	values    []float32
	dimension int
}

func (raw KFCompactChannel) prepare(records []KFRecord, dimension int) (*splineChannel, error) {
	if raw.Handle == 0xffff {
		return nil, nil
	}
	if raw.Basis < 0 || int(raw.Basis) >= len(records) || raw.Data < 0 || int(raw.Data) >= len(records) {
		return nil, errors.New("missing KF spline basis or control data")
	}
	basis, data := &records[raw.Basis], &records[raw.Data]
	if basis.Type != "NiBSplineBasisData" || data.Type != "NiBSplineData" || basis.BasisCount < 4 || !finite32(raw.Start) || !finite32(raw.Stop) || raw.Stop <= raw.Start {
		return nil, errors.New("invalid KF spline interval or basis")
	}
	count := uint64(basis.BasisCount) * uint64(dimension)
	first := uint64(raw.Handle)
	if first+count > uint64(len(data.ShortPoints)) {
		return nil, errors.New("KF spline controls outside source")
	}
	if !finite32(raw.Bias) || !finite32(raw.Multiplier) {
		return nil, errors.New("nonfinite KF spline scale or bias")
	}
	c := &splineChannel{splineBasis: splineBasis{int(basis.BasisCount), raw.Start, raw.Stop}, dimension: dimension, values: make([]float32, int(count))}
	for j, x := range data.ShortPoints[first : first+count] {
		c.values[j] = float32(x)*float32(1.0/32767)*raw.Multiplier + raw.Bias
		if !finite32(c.values[j]) {
			return nil, errors.New("nonfinite KF spline control")
		}
	}
	return c, nil
}
func prepareSpline(raw *KFCompact, records []KFRecord) (*splineTrack, error) {
	s := new(splineTrack)
	for i, handle := range raw.Handles {
		ch := KFCompactChannel{raw.KFSplineSource, handle, raw.Ranges[i*2], raw.Ranges[i*2+1]}
		c, err := ch.prepare(records, [3]int{3, 4, 1}[i])
		if err != nil {
			return nil, err
		}
		if c != nil {
			s.splineBasis = c.splineBasis
			s.channels[i] = c.values
		}
	}
	return s, nil
}
func (s splineBasis) window(time float32) (int, [4]float32) {
	if time <= s.start {
		return 0, [4]float32{1, 0, 0, 0}
	}
	if time >= s.stop {
		return s.count - 4, [4]float32{0, 0, 0, 1}
	}
	scaled := (time - s.start) / (s.stop - s.start) * float32(s.count-3)
	off := min(int(scaled), s.count-4)
	span := off + 3
	knot := func(i int) float32 { return float32(min(max(i-3, 0), s.count-3)) }
	var left, right, weights [4]float32
	weights[0] = 1
	for degree := 1; degree <= 3; degree++ {
		left[degree] = scaled - knot(span+1-degree)
		right[degree] = knot(span+degree) - scaled
		var saved float32
		for r := 0; r < degree; r++ {
			v := weights[r] / (right[r+1] + left[degree-r])
			weights[r] = saved + right[r+1]*v
			saved = left[degree-r] * v
		}
		weights[degree] = saved
	}
	return off, weights
}
func splineComponents(values []float32, dim, start int, weights [4]float32) (out [4]float32) {
	for k, w := range weights {
		for j := range dim {
			out[j] += values[(start+k)*dim+j] * w
		}
	}
	return out
}
func (s *splineChannel) at(t float32) [4]float32 {
	start, weights := s.window(t)
	return splineComponents(s.values, s.dimension, start, weights)
}
func (s *splineTrack) sample(time float32, base KFTransform) KFTransform {
	if s.count == 0 {
		return base
	}
	start, w := s.window(time)
	for i, v := range s.channels {
		if len(v) == 0 {
			continue
		}
		out := splineComponents(v, [3]int{3, 4, 1}[i], start, w)
		switch i {
		case 0:
			copy(base.Translation[:], out[:3])
		case 1:
			base.Rotation = out
		case 2:
			base.Scale = out[0]
		}
	}
	return base
}
func prepareQuat(raw KFTrack) (KFTrack, error) {
	t := KFTrack{Mode: raw.Mode, Keys: append([]KFKey(nil), raw.Keys...)}
	if e := validateTrack(t); e != nil {
		return t, e
	}
	for i := range t.Keys {
		k := &t.Keys[i]
		if i > 0 {
			var dot float32
			for j, v := range k.Value {
				dot += v * t.Keys[i-1].Value[j]
			}
			if dot < 0 {
				for j := range k.Value {
					k.Value[j] = -k.Value[j]
				}
			}
		}
		k.Value[0] = min(max(k.Value[0], -1), 1)
	}
	if t.Mode == 2 || t.Mode == 3 {
		quatControls(t)
	}
	return t, nil
}
func quatAt(t KFTrack, time float32) [4]float32 {
	hi := sort.Search(len(t.Keys), func(i int) bool { return t.Keys[i].Time >= time })
	if hi == 0 {
		return t.Keys[0].Value
	}
	if hi == len(t.Keys) {
		return t.Keys[hi-1].Value
	}
	a, b := t.Keys[hi-1], t.Keys[hi]
	u := (time - a.Time) / (b.Time - a.Time)
	main := fastSlerp(a.Value, b.Value, u)
	if t.Mode == 1 {
		return main
	}
	return fastSlerp(main, fastSlerp(a.Out, b.In, u), 2*(1-u)*u)
}
func fastSlerp(a, b quaternion, u float32) quaternion {
	var dot float32
	for j, x := range a {
		dot += x * b[j]
	}
	correction := 1 - dot*float32(0.8227968811988831)
	blend := func(x float32) float32 {
		return (correction*correction*float32(0.5854921936988831)*(((x+x)-3)*x+1) + 1) * x
	}
	f := blend(u)
	if u < .5 {
		f = 1 - blend(1-u)
	}
	var q [4]float32
	for j, x := range a {
		q[j] = x + (b[j]-x)*f
	}
	return qNormalized(q)
}
