package gfc

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
)

type BarPart struct {
	Fraction float32
	Color    [4]uint8
	HasColor bool
}
type StackedBar struct {
	Count int32
	parts map[int32]BarPart
}

func (b *StackedBar) clone() *StackedBar {
	return &StackedBar{Count: b.Count, parts: maps.Clone(b.parts)}
}

type BarSpan struct {
	Index, X, Width int32
	Color           [4]uint8
	HasColor        bool
}

func (b *StackedBar) Spans(width int32) []BarSpan {
	var left int32
	var spans []BarSpan
	for _, n := range slices.Sorted(maps.Keys(b.parts)) {
		p := b.parts[n]
		amount := int32(float64(width-left) * float64(min(float32(1), max(float32(0), p.Fraction))))
		if amount > 0 {
			spans = append(spans, BarSpan{n, left, amount, p.Color, p.HasColor})
			left += amount
		}
	}
	return spans
}

func (o *Owner) BindColors(lookup func(int32) ([4]float32, error)) { o.lookupColor = lookup }
func (o *Owner) updateBar(s *Screen, method string, args []any) (bool, error) {
	pos, found := s.named[args[0].(string)]
	if !found {
		return false, nil
	}
	b := s.Widgets[pos].Bar
	i := args[1].(int32)
	if b == nil || i < 0 || i >= b.Count {
		return false, fmt.Errorf("stacked bar %q has no segment %d", args[0], i)
	}
	part := b.parts[i]
	switch method {
	case "setBarPercentage":
		part.Fraction = float32(min(float64(1), args[2].(float64)))
	case "setStackedBarColorsRGB":
		for j := range part.Color {
			c := args[j+2].(int32)
			if c < 0 || c > 255 {
				return false, errors.New("stacked bar RGBA value outside byte range")
			}
			part.Color[j] = uint8(c)
		}
		part.HasColor = true
	default:
		if o.lookupColor == nil {
			return false, errors.New("stacked bar has no active ColorInfo provider")
		}
		color, e := o.lookupColor(args[2].(int32))
		if e != nil {
			return false, e
		}
		scale := float32(1)
		if method == "setStackedBarColorsAlpha" {
			scale = float32(args[3].(float64))
		}
		if !(scale >= 0 && scale <= 1) {
			return false, errors.New("invalid stacked bar color multiplier")
		}
		for j, c := range color {
			if !(c >= 0 && c <= 1) || math.IsNaN(float64(c)) {
				return false, errors.New("invalid SDK stacked bar color")
			}
			part.Color[j] = uint8(c * scale * 255)
		}
		part.HasColor = true
	}
	if b.parts[i] == part {
		return false, nil
	}

	if frame := o.view.Load(); frame != nil {
		if before := frame.screens[s.handle]; before != nil {
			if old, found := before.named[s.Widgets[pos].Name]; found && before.Widgets[old].Bar == b {
				b = b.clone()
				s.Widgets[pos].Bar = b
			}
		}
	}

	if b.parts == nil {
		b.parts = make(map[int32]BarPart)
	}
	b.parts[i] = part
	return true, nil
}
