// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type CurrentMeterBank struct {
	Width, Height, Margin          float32
	NativeCount                    uint32
	TypeGaps                       bool
	Background                     [4]float32
	colors                         [][4]float32
	fractions                      []float32
	started, initialized, released bool
	failure                        error
}

func (b *CurrentMeterBank) fail(err error) error {
	if b.failure == nil {
		b.failure = err
	}
	return b.failure
}

func (b *CurrentMeterBank) InitializeBank(width, height float32, types uint32, margin float32, typeGaps bool) error {
	if b == nil {
		return errors.New("meter bank has no retained allocation")
	}
	if b.failure != nil {
		return b.failure
	}
	if b.started {
		return errors.New("meter bank constructor already entered")
	}
	b.started = true
	b.Width, b.Height = width, height
	b.TypeGaps, b.Margin = typeGaps, margin
	n := types
	if typeGaps {
		n = 2*types - 1
	}
	b.NativeCount = n
	b.Background = [4]float32{1, 1, 1, 1}

	if uint64(n)*16 > math.MaxUint32 {
		return b.fail(errors.New("meter RGBA allocation exceeds native byte expression"))
	}
	b.colors = make([][4]float32, int(n))
	b.fractions = make([]float32, int(n))

	d := meterUnsignedX87(n)
	for i := uint32(0); i < n; i++ {
		if typeGaps && i&1 != 0 {
			b.colors[i] = b.Background
		} else {
			value := float32(pc24.Div(meterUnsignedX87(i), d))
			b.colors[i] = [4]float32{1, value, value, 1}
		}
		denominator := d
		if typeGaps {
			denominator = pc24.Sub(d, float64(n>>1))
		}
		b.fractions[i] = float32(pc24.Div(1, denominator))
	}
	b.initialized = true
	return nil
}

func meterUnsignedX87(value uint32) float64 {
	result := float64(int32(value))
	if int32(value) < 0 {
		result = pc24.Add(result, 4294967296)
	}
	return result
}

func (b *CurrentMeterBank) SetBackground(value [4]float32) error {
	if err := b.live(); err != nil {
		return err
	}
	b.Background = value
	if b.TypeGaps {
		for i := uint32(1); i < b.NativeCount; i += 2 {
			b.colors[i] = value
		}
	}
	return nil
}

func (b *CurrentMeterBank) SetTypeColor(index uint32, value [4]float32) error {
	if err := b.live(); err != nil {
		return err
	}
	slot := uint64(index)
	if b.TypeGaps {
		slot *= 2
	}
	if slot >= uint64(b.NativeCount) {
		return b.fail(errors.New("meter type color reached outside its physical bank"))
	}
	b.colors[slot] = value
	return nil
}

func (b *CurrentMeterBank) live() error {
	if b == nil || !b.initialized || b.released {
		return errors.New("meter bank is not a live constructed allocation")
	}
	return b.failure
}

func (b *CurrentMeterBank) ConstructorGeometry() ([]BarVertex, []int32, error) {
	if err := b.live(); err != nil {
		return nil, nil, err
	}
	n := uint64(b.NativeCount)
	if n == 0 || 2*n+6 > math.MaxUint16 || 2*n+2 > math.MaxUint16 {
		return nil, nil, errors.New("meter topology exceeds physical NiTriShapeData streams")
	}
	vertices, indices := segmentedMeterAt(int(n), b.TypeGaps, b.Width, b.Width, b.Height, b.Margin,
		b.Background, func(i int) [4]float32 { return b.colors[i] },
		func(i int) float32 { return b.fractions[i] }, false)
	return vertices, indices, nil
}

func (b *CurrentMeterBank) ReleaseStorage() error {
	if b == nil || !b.initialized {
		return errors.New("meter bank release lacks its completed allocation")
	}
	if b.released {
		return nil
	}
	b.fractions = nil
	b.colors = nil
	b.released = true
	return nil
}
