package presentation

import (
	"errors"
	"math"
)

type UnitHealthBar struct {
	Visible                     bool
	ConstructorWidth, Width     float32
	Count, Attack, Defend, Dead int
	AttackPart, DefendPart      float32
	AttackColor, DefendColor    [4]float32
}
type BarVertex struct {
	XYZ  [3]float32
	RGBA [4]float32
	UV   [2]float32
}

func NewUnitHealthBar(count, attack, defend, dead int, width float32) (*UnitHealthBar, error) {
	if count <= 0 || attack < 0 || defend < 0 || dead < 0 || max(attack, defend, dead) >= count || attack == defend || attack == dead || defend == dead || math.IsNaN(float64(width)) || math.IsInf(float64(width), 0) {
		return nil, errors.New("invalid SDK health bar definition")
	}

	if int64(count) > (math.MaxUint16-4)/4 {
		return nil, errors.New("health bar exceeds native Gamebryo vertex stream")
	}
	return &UnitHealthBar{Count: count, Attack: attack, Defend: defend, Dead: dead, ConstructorWidth: width, Width: width,
		AttackPart: 1 / float32(count), DefendPart: 1 / float32(count), AttackColor: [4]float32{0, 1, 0, 1}, DefendColor: [4]float32{0, 1, 0, .7}}, nil
}

type HealthStrength struct {
	First, Second, Maximum, DefineWidth, Modifier, WidthModifier float32
	MaxHP, Damage                                                int32
	Dead, Defending, Selected                                    bool
}

func (b UnitHealthBar) Update(v HealthStrength) (UnitHealthBar, error) {
	correction := float64(v.DefineWidth) / (float64(v.Modifier) * 20)
	first, second, limit := float32(float64(v.First)+correction), float32(float64(v.Second)+correction), float32(float64(v.Maximum)+correction)
	if v.Dead {
		first, second = 0, 0
	}
	inverse := 1 / float64(limit)
	b.Width = float32(float64(v.WidthModifier) * float64(limit))
	b.AttackPart = float32(inverse * float64(first))
	b.DefendPart = max(float32(0), float32(float64(float32(inverse))*float64(second)-float64(b.AttackPart)))
	for _, x := range []float32{b.Width, b.AttackPart, b.DefendPart} {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return b, errors.New("invalid SDK health strength or modifier")
		}
	}
	b.Visible = true
	color := [4]float32{1, 0, 0, 1}
	if v.Damage < (v.MaxHP*2)/3 {
		color[1] = 1
		if v.Damage < v.MaxHP/3 {
			color[0] = 0
		}
	}
	b.AttackColor = color
	color[3] = .5
	if v.Defending {
		color[3] = .8
	} else if v.Selected {
		color[3] = .2
	}
	b.DefendColor = color
	return b, nil
}

func (b UnitHealthBar) Geometry() ([]BarVertex, []int32) {
	return b.geometry(false, true)
}

func (b UnitHealthBar) CurrentGeometry(constructor bool) ([]BarVertex, []int32) {
	vertices, indices := b.geometry(constructor, false)
	if constructor {

		for index := 0; index < 4; index++ {
			vertices[index].RGBA = [4]float32{1, 1, 1, 1}
		}
	}
	return vertices, indices
}

func (b UnitHealthBar) geometry(constructor, centered bool) ([]BarVertex, []int32) {
	def := float32(1) / float32(b.Count)
	colors := func(index int) [4]float32 {
		if index%2 != 0 {
			if constructor {
				return [4]float32{1, 1, 1, 1}
			}
			return [4]float32{}
		}
		if constructor {
			f := float32(float64(index) / float64(2*b.Count-1))
			return [4]float32{1, f, f, 1}
		}
		switch index / 2 {
		case b.Attack:
			return b.AttackColor
		case b.Defend:
			return b.DefendColor
		case b.Dead:
			return [4]float32{0, 0, 0, .5}
		default:
			f := float32(float64(index) / float64(2*b.Count-1))
			return [4]float32{1, f, f, 1}
		}
	}
	fraction := func(index int) float32 {
		if constructor {
			return def
		}
		switch index / 2 {
		case b.Attack:
			return b.AttackPart
		case b.Defend:
			return b.DefendPart
		}
		return def
	}
	return segmentedBarAt(b.Count, b.ConstructorWidth, b.Width, 10, 2, colors, fraction, centered)
}

func segmentedBar(count int, outerWidth, width, height, margin float32, colors func(int) [4]float32, fraction func(int) float32) ([]BarVertex, []int32) {
	return segmentedBarAt(count, outerWidth, width, height, margin, colors, fraction, true)
}

func segmentedBarAt(count int, outerWidth, width, height, margin float32, colors func(int) [4]float32, fraction func(int) float32, centered bool) ([]BarVertex, []int32) {
	return segmentedMeterAt(2*count-1, true, outerWidth, width, height, margin, [4]float32{}, colors, fraction, centered)
}
