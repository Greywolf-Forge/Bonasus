// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"

	"bonasusx5/internal/pc24"
)

type currentCompactBasis struct {
	words            [8]uint32
	known            uint8
	life             currentAnimationLifetime
	record           int
	loaded, physical bool
}

func newCurrentCompactBasis(count uint32) *currentCompactBasis {
	return &currentCompactBasis{
		words: [8]uint32{count, 0, 0, 0, 0, 0xbf800000, 0, 3},
		known: 0xe1,
	}
}

func (b *currentCompactBasis) read(field uint, operation string) (uint32, error) {
	if b.known&(1<<field) == 0 {
		return 0, unsupportedCurrent("compact spline %s: unknown field +%02X in basis", operation, 8+4*field)
	}
	return b.words[field], nil
}

func (b *currentCompactBasis) store(field uint, word uint32) {
	b.words[field] = word
	b.known |= 1 << field
}

func (b *currentCompactBasis) weight(index int, value float64) {
	b.store(uint(index+1), math.Float32bits(float32(value)))
}

func (b *currentCompactBasis) update(at float32) (int32, int32, error) {
	if b.physical && (b.life.terminal || !b.loaded) {
		return 0, 0, unsupportedCurrent("compact spline time read requires a live, loaded basis")
	}
	raw, err := b.read(5, "time read")
	if err != nil {
		return 0, 0, err
	}
	if raw == math.Float32bits(at) {
		first, err := b.read(6, "first support index")
		if err != nil {
			return 0, 0, err
		}
		last, err := b.read(7, "last support index")
		return int32(first), int32(last), err
	}
	countWord, err := b.read(0, "control point count")
	if err != nil {
		return 0, 0, err
	}
	b.store(5, math.Float32bits(at))
	count := int32(countWord)
	m := int32(countWord - 3)
	scaled := pc24.Mul(float64(m), float64(at))
	last := int32(countWord - 1)
	if at < 1 {
		last = int32(uint32(currentCompactTruncate(scaled)) + 3)
	}
	first := int32(uint32(last) - 3)
	b.store(6, uint32(first))
	u := float64(float32(scaled))
	b.store(7, uint32(last))
	switch {
	case count >= 7:
		b.weightsGeneral(m, last, u)
	case count == 6:
		b.weightsSix(last, u)
	case count == 5:
		b.weightsFive(last, u)
	case count == 4:
		b.weightsFour(u)
	}
	return first, last, nil
}

func currentCompactTruncate(value float64) int32 {

	if math.IsNaN(value) || value >= 2147483648 || value < -2147483648 {
		return -2147483648
	}
	return int32(value)
}

func (b *currentCompactBasis) weightsFour(u float64) {
	mul := pc24.Mul
	v := pc24.Sub(1, u)
	vv, uu := mul(v, v), mul(u, u)
	b.weight(0, mul(vv, v))
	b.weight(1, mul(mul(vv, u), 3))
	b.weight(2, mul(mul(uu, v), 3))
	b.weight(3, mul(uu, u))
}

func (b *currentCompactBasis) weightsFive(last int32, u float64) {
	add, sub, mul := pc24.Add, pc24.Sub, pc24.Mul
	spill := func(v float64) float64 { return float64(float32(v)) }
	if last == 3 {
		v, z, h := sub(1, u), sub(2, u), mul(u, .5)
		vv := mul(v, v)
		a := spill(mul(add(mul(h, z), mul(v, u)), .5))
		c := spill(mul(h, h))
		b.weight(0, mul(vv, v))
		b.weight(1, add(mul(a, z), mul(vv, u)))
		b.weight(2, add(mul(c, z), mul(a, u)))
		b.weight(3, mul(c, u))
		return
	}

	a, z, h := sub(u, 1), sub(2, u), mul(u, .5)
	aa := spill(mul(a, a))
	v := sub(1, h)
	vv := spill(mul(v, v))
	middle := mul(v, add(h, a))
	b.weight(0, mul(vv, z))
	b.weight(1, add(mul(middle, z), mul(vv, u)))
	b.weight(2, add(mul(aa, z), mul(middle, u)))
	b.weight(3, mul(aa, a))
}

func (b *currentCompactBasis) weightsSix(last int32, u float64) {
	add, sub, mul := pc24.Add, pc24.Sub, pc24.Mul
	spill := func(v float64) float64 { return float64(float32(v)) }
	third := float64(math.Float32frombits(0x3eaaaaab))
	if last == 3 {
		v, z, h := sub(1, u), sub(2, u), mul(u, .5)
		vv := spill(mul(v, v))
		a := spill(mul(add(mul(h, z), mul(v, u)), .5))
		c := spill(mul(mul(h, u), third))
		b.weight(0, mul(vv, v))
		b.weight(1, add(mul(a, z), mul(vv, u)))
		b.weight(2, add(mul(sub(3, u), c), mul(a, u)))
		b.weight(3, mul(c, u))
		return
	}
	a := sub(u, 1)
	if last == 4 {
		z, v, h := sub(3, u), sub(1, mul(u, .5)), mul(a, .5)
		vv := spill(mul(v, v))
		middle := spill(mul(add(mul(h, z), mul(v, u)), third))
		hh := spill(mul(h, h))
		b.weight(0, mul(sub(2, u), vv))
		b.weight(1, add(mul(middle, z), mul(vv, u)))
		b.weight(2, add(mul(hh, z), mul(middle, u)))
		b.weight(3, mul(hh, a))
		return
	}

	z, v := sub(u, 2), sub(3, u)
	h := mul(.5, v)
	zz := spill(mul(z, z))
	left := mul(mul(h, v), third)
	middle := spill(mul(add(mul(v, z), mul(h, a)), .5))
	b.weight(0, mul(left, v))
	b.weight(1, add(mul(middle, v), mul(left, u)))
	b.weight(2, add(mul(zz, v), mul(middle, a)))
	b.weight(3, mul(zz, z))
}

func (b *currentCompactBasis) weightsGeneral(m, last int32, u float64) {
	add, sub, mul := pc24.Add, pc24.Sub, pc24.Mul
	spill := func(v float64) float64 { return float64(float32(v)) }
	third := float64(math.Float32frombits(0x3eaaaaab))

	a, kb := float64(0), float64(0)
	if last > 5 {
		a = float64(last - 5)
	}
	if last > 4 {
		kb = spill(float64(last - 4))
	}
	kc, kd := spill(float64(last-3)), spill(float64(last-2))
	ke := spill(float64(min(last-1, m)))
	kf := float64(last)
	if last >= m {
		kf = spill(float64(m))
	}
	hl, hr, cl, cm, cr := .5, .5, third, third, third
	if last == 3 {
		hl, cl, cm = 1, 1, .5
	} else if last == 4 {
		cl = .5
	}
	if last == m+2 {
		hr, cm, cr = 1, .5, 1
	} else if last == m+1 {
		cr = .5
	}
	l1, l2 := spill(sub(u, kb)), spill(sub(u, kc))
	r0, r1 := sub(kd, u), spill(sub(ke, u))
	p, q := mul(hl, r0), mul(l2, hr)
	f := spill(mul(mul(p, r0), cl))
	g := spill(mul(add(mul(r1, q), mul(p, l1)), cm))
	h := spill(mul(mul(q, l2), cr))
	b.weight(0, mul(f, r0))
	b.weight(1, add(mul(sub(u, a), f), mul(g, r1)))
	b.weight(2, add(mul(sub(kf, u), h), mul(g, l1)))
	b.weight(3, mul(h, l2))
}

type currentCompactData struct {
	source                 *KFRecord
	life                   currentAnimationLifetime
	record                 int
	loaded, physical       bool
	floatCount, shortCount uint32
	allocated, freed       uint8
}
type currentCompactInput struct {
	dataRecord, basisRecord int32
	data                    *currentCompactData
	basis                   *currentCompactBasis
	dataIssue, basisIssue   error
}

func (s *currentCompactInput) sample(normalized float32, handle uint32, bias, multiplier float32, dimension int, store func(int, float32)) error {
	if dimension != 1 && dimension != 3 && dimension != 4 || store == nil {
		return fmt.Errorf("unsupported compact Data output dimension %d", dimension)
	}
	if s == nil {
		return unsupportedCurrent("compact input lacks its physical loaded Data/Basis links")
	}
	if s.basisIssue != nil {
		return s.basisIssue
	}
	if s.basis == nil {
		if s.basisRecord == -1 {
			return unsupportedCurrent("compact spline time read has a null basis")
		}
		return unsupportedCurrent("compact spline time read refers to a foreign basis #%d", s.basisRecord)
	}
	first, last, err := s.basis.update(normalized)
	if err != nil {
		return err
	}
	if s.dataIssue != nil {
		return s.dataIssue
	}
	if s.data == nil || s.data.source == nil {
		if s.dataRecord == -1 {
			return unsupportedCurrent("compact spline control point read has null data")
		}
		return unsupportedCurrent("compact spline control point read refers to foreign data #%d", s.dataRecord)
	}
	if s.data.physical && (s.data.life.terminal || !s.data.loaded || s.data.freed&2 != 0) {
		return unsupportedCurrent("compact spline control point read requires live, loaded storage")
	}
	shorts := s.data.source.ShortPoints
	var decoded [16]float32
	base := uint32(uint32(first)*uint32(dimension)+handle) * 2
	inverse := float64(math.Float32frombits(0x38000100))
	for j := 0; j < 4*dimension; j++ {

		offset := base + uint32(j)*2
		index := uint64(offset / 2)
		if index >= uint64(len(shorts)) {
			return unsupportedCurrent("compact spline sample %d (lane %d) missing at byte offset %08X", j, j%4, offset)
		}
		decoded[j] = float32(pc24.Add(pc24.Mul(pc24.Mul(float64(shorts[index]), inverse), float64(multiplier)), float64(bias)))
	}
	word, err := s.basis.read(1, "initial weight")
	if err != nil {
		return err
	}
	weight := float64(math.Float32frombits(word))
	var output [4]float32
	for component := 0; component < dimension; component++ {
		output[component] = float32(pc24.Mul(weight, float64(decoded[component])))
		store(component, output[component])
	}

	next := int32(uint32(first) + 1)
	if next > last {
		return nil
	}
	remaining := uint32(last) - uint32(next) + 1
	for n := uint32(1); remaining != 0; n, remaining = n+1, remaining-1 {
		if n > 3 {
			return unsupportedCurrent("compact spline evaluation needs more than four basis weights")
		}
		word, err = s.basis.read(uint(n+1), "accumulated weight")
		if err != nil {
			return err
		}
		weight = float64(math.Float32frombits(word))
		for component := 0; component < dimension; component++ {
			output[component] = float32(pc24.Add(pc24.Mul(weight, float64(decoded[int(n)*dimension+component])), float64(output[component])))
			store(component, output[component])
		}
	}
	return nil
}

func currentCompactTime(at float32, source KFSplineSource) float32 {
	return float32(pc24.Div(pc24.Sub(float64(at), float64(source.Start)), pc24.Sub(float64(source.Stop), float64(source.Start))))
}
