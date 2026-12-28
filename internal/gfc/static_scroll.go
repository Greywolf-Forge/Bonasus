package gfc

import (
	"fmt"
	"math"
	"math/big"
)

type ScrollGeometry struct {
	Start, Track, Grip, Travel, Maximum int32
	GripPresent                         bool
}

type scrollPlacement uint8

const (
	scrollStrict scrollPlacement = iota
	scrollCollapsed
	scrollClipped
)

func ScrollRangeGeometry(maximum, full, length, first, last, minimum int32, inset [2]int32) (ScrollGeometry, error) {
	return scrollRangeGeometry(maximum, full, length, first, last, minimum, inset, scrollStrict)
}

func SourceScrollRangeGeometry(maximum, full, length, first, last, minimum int32, inset [2]int32) (ScrollGeometry, error) {
	return scrollRangeGeometry(maximum, full, length, first, last, minimum, inset, scrollCollapsed)
}

func ClippedScrollRangeGeometry(maximum, full, length, first, last, minimum int32, inset [2]int32) (ScrollGeometry, error) {
	return scrollRangeGeometry(maximum, full, length, first, last, minimum, inset, scrollClipped)
}

func scrollRangeGeometry(maximum, full, length, first, last, minimum int32, inset [2]int32, placement scrollPlacement) (ScrollGeometry, error) {
	if maximum < 0 || full < -1 || maximum > 0 && full < maximum {
		return ScrollGeometry{}, fmt.Errorf("invalid source Scroll range/full")
	}
	if maximum == 0 {
		return proportionalScrollGeometry(length, first, last, minimum, inset, 0, 0, 0, false, placement)
	}
	total := uint32(full) + 1
	visible := uint32(full) - uint32(maximum) + 1
	g, err := proportionalScrollGeometry(length, first, last, minimum, inset, maximum, visible, total, true, placement)

	g.GripPresent = err == nil && g.Grip < g.Track
	return g, err
}

func StaticEditScrollGeometry(client, content, length, first, last, minimum int32) (ScrollGeometry, error) {
	if client <= 0 || content <= 0 {
		return ScrollGeometry{}, fmt.Errorf("invalid ordinary Scroll geometry")
	}
	return proportionalScrollGeometry(length, first, last, minimum, [2]int32{},
		max(int32(0), content-client), uint32(client), uint32(content), true, scrollStrict)
}

func proportionalScrollGeometry(length, first, last, minimum int32, inset [2]int32, maximum int32, visible, total uint32, present bool, placement scrollPlacement) (ScrollGeometry, error) {
	if length <= 0 || first < 0 || last < 0 || minimum <= 0 {
		return ScrollGeometry{}, fmt.Errorf("invalid ordinary Scroll geometry")
	}
	start := int64(first) - int64(inset[0])
	remaining := int64(length) - int64(first) - int64(last)
	if placement != scrollStrict {
		if placement != scrollClipped && (first > length || last > length) {
			return ScrollGeometry{}, fmt.Errorf("Scroll collapsed client outside supported source allocation")
		}
		remaining = max(int64(0), remaining)
	}
	track := remaining + int64(inset[0]) + int64(inset[1])
	end := start + track
	limit := int64(length)
	if placement == scrollClipped && remaining == 0 {
		limit = min(int64(math.MaxInt32), int64(first)+int64(last))
	}

	arrowOnly := placement == scrollClipped && remaining == 0 && inset == [2]int32{}
	if start < 0 || end > limit || track <= 0 && !arrowOnly || track > math.MaxInt32 {
		return ScrollGeometry{}, fmt.Errorf("Scroll track outside its native allocation")
	}
	g := ScrollGeometry{Start: int32(start), Track: int32(track), Maximum: maximum, GripPresent: present}
	if !present {

		return g, nil
	}
	if placement == scrollStrict && track < int64(minimum) || total == 0 {
		return ScrollGeometry{}, fmt.Errorf("Scroll track cannot contain its source minimum grip")
	}

	working := max(uint32(minimum), uint32(track))
	grip := (visible * working) / total
	grip = max(uint32(minimum), min(working, grip))
	if grip > 64000 {
		return ScrollGeometry{}, fmt.Errorf("Scroll grip exceeds source placement domain")
	}

	g.Grip, g.Travel = int32(grip), max(int32(0), int32(track)-int32(grip))
	return g, nil
}

type ScrollRange struct {
	Maximum, Travel, Value, Pixel int32
}

func NewScrollRange(maximum, travel, value int32) (ScrollRange, error) {
	r := ScrollRange{Maximum: maximum, Travel: travel}
	if maximum < 0 || travel < 0 {
		return r, fmt.Errorf("invalid ordinary Scroll range")
	}
	err := r.SetValue(value)
	return r, err
}

func (r ScrollRange) valid() bool {
	return r.Maximum >= 0 && r.Travel >= 0 && r.Value >= 0 && r.Value <= r.Maximum && r.Pixel >= 0 && r.Pixel <= r.Travel
}

func scrollRangeMap(value, maximum, travel int32, pixelToValue bool) int32 {
	var span, result, numerator, divisor, half big.Float
	span.SetPrec(24).SetMode(big.ToNearestEven).SetInt64(int64(maximum))
	result.SetPrec(24).SetMode(big.ToNearestEven)
	half.SetFloat64(.5)
	bound := travel
	if pixelToValue {
		numerator.SetInt64(int64(value))
		divisor.SetInt64(int64(max(int32(1), travel)))
		result.Quo(&numerator, &divisor)
		result.Mul(&result, &span)

		if result.Sign() <= 0 {
			half.Neg(&half)
		}
		bound = maximum
	} else {
		if maximum == 0 {
			span.SetInt64(1)
		}
		result.SetInt64(int64(value))
		result.Quo(&result, &span)
		divisor.SetInt64(int64(travel))
		result.Mul(&result, &divisor)
	}
	result.Add(&result, &half)

	n, _ := result.Int64()
	return int32(max(int64(0), min(int64(bound), n)))
}

func (r ScrollRange) PixelFor(value int32) int32 {
	return scrollRangeMap(max(int32(0), min(r.Maximum, value)), r.Maximum, r.Travel, false)
}

func (r ScrollRange) ValueFor(pixel int32) int32 {
	return scrollRangeMap(max(int32(0), min(r.Travel, pixel)), r.Maximum, r.Travel, true)
}

func (r *ScrollRange) SetValue(value int32) error {
	if !r.valid() {
		return fmt.Errorf("invalid Scroll value setter state")
	}
	value = max(int32(0), min(r.Maximum, value))
	if value == r.Value {
		return nil
	}
	pixel := r.PixelFor(value)
	if pixel > 64000 {
		return fmt.Errorf("Scroll pixel exceeds source placement domain")
	}
	r.Value, r.Pixel = value, pixel
	return nil
}

func (r *ScrollRange) SetPixel(pixel int32) error {
	if !r.valid() {
		return fmt.Errorf("invalid Scroll pixel setter state")
	}
	pixel = max(int32(0), min(r.Travel, pixel))
	if pixel > 64000 {
		return fmt.Errorf("Scroll pixel exceeds source placement domain")
	}
	if pixel != r.Pixel {
		r.Pixel, r.Value = pixel, r.ValueFor(pixel)
	}
	return nil
}

type ScrollDrag struct {
	Range                        ScrollRange
	OriginalValue, OriginalPixel int32
	TrackingValue, TrackingPixel int32
	anchor                       int32
	active                       bool
}

func BeginScrollDrag(r ScrollRange, point int32) (ScrollDrag, error) {
	anchor := r.Pixel - point
	if !r.valid() || r.Maximum <= 0 || r.Travel <= 0 || r.Pixel > 64000 {
		return ScrollDrag{}, fmt.Errorf("invalid ordinary direct Scroll drag")
	}
	return ScrollDrag{Range: r, OriginalValue: r.Value, OriginalPixel: r.Pixel, TrackingValue: r.Value, TrackingPixel: r.Pixel, anchor: anchor, active: true}, nil
}

func (d *ScrollDrag) Move(point int32) (bool, error) {
	if !d.active {
		return false, nil
	}

	if point-d.TrackingPixel == d.anchor {
		return false, nil
	}
	raw := max(int32(0), d.anchor+point)
	pixel := min(d.Range.Travel, raw)
	if pixel > 64000 {
		return false, fmt.Errorf("Scroll drag pixel exceeds source placement domain")
	}
	d.TrackingValue, d.TrackingPixel = d.Range.ValueFor(pixel), pixel
	d.Range.Pixel = pixel
	return true, nil
}

func (d *ScrollDrag) Release() (ScrollRange, error) {
	if !d.active {
		return d.Range, nil
	}

	if err := d.Range.SetValue(d.TrackingValue); err != nil {
		return d.Range, err
	}
	d.active = false
	return d.Range, nil
}

func (d *ScrollDrag) Cancel() (ScrollRange, error) {
	if !d.active {
		return d.Range, nil
	}
	d.active = false
	if d.OriginalPixel != d.TrackingPixel {

		err := d.Range.SetPixel(d.OriginalPixel)
		return d.Range, err
	}
	if d.OriginalValue != d.TrackingValue {
		err := d.Range.SetValue(d.OriginalValue)
		return d.Range, err
	}
	return d.Range, nil
}

func (d ScrollDrag) Active() bool { return d.active }
