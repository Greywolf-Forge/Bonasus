package gfc

import (
	"fmt"
	"math"
	"slices"

	"bonasusx5/internal/gfc/theme"
)

type SliderItem struct {
	Location     int32
	Level        uint32
	Repeat       bool
	Size, Offset [2]int32
	Margin       [4]int32
}

type SliderItemPlacement struct {
	Item     int
	Location int32
	Rect     Rect
}

type SliderItemLayout struct {
	Items       []SliderItemPlacement
	Bounds      Rect
	Footprint   Rect
	ChildLength int32
}

type sliderItemRect struct{ left, top, right, bottom int64 }

func (r sliderItemRect) width() int64  { return r.right - r.left + 1 }
func (r sliderItemRect) height() int64 { return r.bottom - r.top + 1 }
func (r sliderItemRect) move(x, y int64) sliderItemRect {
	return sliderItemRect{r.left + x, r.top + y, r.right + x, r.bottom + y}
}
func (r sliderItemRect) rect() (Rect, error) {
	for _, n := range []int64{r.left, r.top, r.right, r.bottom, r.width(), r.height()} {
		if n < math.MinInt32 || n > math.MaxInt32 {
			return Rect{}, fmt.Errorf("slider item geometry exceeds native coordinates")
		}
	}
	return Rect{int32(r.left), int32(r.top), int32(r.width()), int32(r.height())}, nil
}
func (r sliderItemRect) empty() bool { return r.width() <= 0 || r.height() <= 0 }
func unionSliderItems(a, b sliderItemRect) sliderItemRect {
	if a.empty() {
		return b
	}
	if b.empty() {
		return a
	}
	return sliderItemRect{min(a.left, b.left), min(a.top, b.top), max(a.right, b.right), max(a.bottom, b.bottom)}
}

type sliderPlacedItem struct {
	item     int
	location int32
	level    uint32
	rect     sliderItemRect
}

func (s ScreenSlider) layoutItems(items []SliderItem, length int32) ([]sliderPlacedItem, sliderItemRect, error) {
	empty := sliderItemRect{0, 0, -1, -1}
	if s.Minimum > s.Maximum || length < 1 {
		return nil, empty, fmt.Errorf("invalid slider item range or child length")
	}
	mapper := s
	mapper.pixelLimit, mapper.pixelLimitSet = max(length-1, 1), true
	groups := make(map[int32][]sliderPlacedItem)
	for index, item := range items {
		if item.Size[0] <= 0 || item.Size[1] <= 0 {
			return nil, empty, fmt.Errorf("slider item extent requires the positive-size source profile")
		}
		for _, m := range item.Margin {
			if m < 0 {
				return nil, empty, fmt.Errorf("negative slider item margin")
			}
		}
		if item.Repeat && item.Location != 1 {
			return nil, empty, fmt.Errorf("slider repeat interval requires its source profile")
		}
		if !item.Repeat && (item.Location < s.Minimum || item.Location > s.Maximum) {
			return nil, empty, fmt.Errorf("slider item outside its value range")
		}
		location := item.Location
		if item.Repeat {
			location = s.Minimum
		}
		for {
			stack := groups[location]
			if len(stack) == 0 || stack[len(stack)-1].level <= item.Level {
				pixel := int64(mapper.Pixel(location))
				previous := sliderItemRect{pixel, 0, pixel, 0}
				first := len(stack) == 0
				if !first {
					previous = stack[len(stack)-1].rect
				}

				edge := sliderItemRect{
					previous.left - int64(item.Margin[2]),
					previous.top - int64(item.Margin[3]),
					previous.right + int64(item.Margin[0]),
					previous.bottom + int64(item.Margin[1]),
				}
				width, height := int64(item.Size[0]), int64(item.Size[1])
				x := edge.left + edge.width()/2 - width/2 - int64(item.Offset[0])
				y := edge.top - height - int64(item.Offset[1])
				if first {
					y++
				}
				r := sliderItemRect{x, y, x + width - 1, y + height - 1}
				groups[location] = append(stack, sliderPlacedItem{index, location, item.Level, r})
			}
			if !item.Repeat {
				break
			}

			next := max(int64(location)+1, int64(mapper.Stop(mapper.Pixel(location)+1)))
			if next > int64(s.Maximum) || next <= int64(location) || mapper.Pixel(int32(next)) >= length {
				break
			}
			location = int32(next)
		}
	}
	keys := make([]int32, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	var out []sliderPlacedItem
	bounds := empty
	for _, key := range keys {
		for _, item := range groups[key] {
			out = append(out, item)
			bounds = unionSliderItems(bounds, item.rect)
		}
	}
	return out, bounds, nil
}

func (s ScreenSlider) InItemAllocation(box Rect, items []SliderItem, metrics theme.SliderItemMetrics) (ScreenSlider, SliderItemLayout, error) {
	var result SliderItemLayout
	if s.Vertical {
		return s, result, fmt.Errorf("vertical slider items require their source allocation profile")
	}
	base, err := s.InControlAllocation(box, false)
	if err != nil {
		return s, result, err
	}
	if len(items) == 0 {
		return base, result, nil
	}
	m := s.Metrics
	get := func(v [4]int, i int) int64 { return int64(v[i]) }
	hit := sliderItemRect{
		int64(base.hit.X), get(m.TrackGripMargin, 1),
		int64(base.hit.X) + int64(base.hit.Width) - 1,
		get(m.TrackGripMargin, 1) + int64(base.hit.Height) - 1,
	}
	plainShift := int64(base.hit.Y) - hit.top
	grip := sliderItemRect{
		int64(base.grip.X) + get(m.GripInset, 0),
		int64(base.grip.Y) + get(m.GripInset, 1) - plainShift,
		int64(base.grip.X) + int64(base.grip.Width) - 1 - get(m.GripInset, 2),
		int64(base.grip.Y) + int64(base.grip.Height) - 1 - get(m.GripInset, 3) - plainShift,
	}
	length := base.hit.Width
	placed, bounds, err := s.layoutItems(items, length)
	if err != nil {
		return s, result, err
	}
	if bounds.empty() {
		return base, result, nil
	}
	n := max(int64(box.Width)-get(m.Margin, 0)-get(m.Margin, 2),
		int64(m.Grip[0])+get(m.TrackMargin, 0)+get(m.TrackMargin, 2)+get(m.TrackGripMargin, 0)+get(m.TrackGripMargin, 2))
	limitLeft := get(m.TrackGripMargin, 0)
	limitRight := max(1, n-get(m.TrackMargin, 0)-get(m.TrackMargin, 2)) - get(m.TrackGripMargin, 2) - 1
	dl := max(0, limitLeft-(hit.left+bounds.left))
	dr := max(0, hit.left+bounds.right-limitRight)
	childLength := int32(max(1, int64(length)-dl-dr))
	if dl != 0 || dr != 0 {
		if hit.left+dl <= hit.right-dr {
			hit.left += dl
			hit.right -= dr
		}

		grip = grip.move(dl, 0)
		placed, bounds, err = s.layoutItems(items, childLength)
		if err != nil {
			return s, result, err
		}
	}

	dx := hit.left
	dy := hit.top - int64(metrics.Offset[1]) - 1 - bounds.bottom
	bounds = bounds.move(dx, dy)
	union := unionSliderItems(unionSliderItems(hit, grip), bounds)
	innerHeight := int64(box.Height) - get(m.Margin, 1) - get(m.Margin, 3)
	shift := get(m.Margin, 1) + innerHeight/2 - union.height()/2 - union.top
	hit = hit.move(0, shift)
	grip = grip.move(0, shift)
	bounds = bounds.move(0, shift)
	track := sliderItemRect{
		hit.left - get(m.TrackGripMargin, 0), hit.top - get(m.TrackGripMargin, 1),
		hit.right + get(m.TrackGripMargin, 2), hit.bottom + get(m.TrackGripMargin, 3),
	}
	grip.left -= get(m.GripInset, 0)
	grip.top -= get(m.GripInset, 1)
	grip.right += get(m.GripInset, 2)
	grip.bottom += get(m.GripInset, 3)
	base.hit, err = hit.rect()
	if err != nil {
		return s, result, err
	}
	base.track, err = track.rect()
	if err != nil {
		return s, result, err
	}
	base.grip, err = grip.rect()
	if err != nil {
		return s, result, err
	}

	base.Length = base.hit.Width
	base.pixelLimit, base.pixelLimitSet = max(base.Length-1, 0), true
	if int64(base.grip.X)+int64(base.pixelLimit)+int64(base.grip.Width)-1 > math.MaxInt32 {
		return s, result, fmt.Errorf("slider item grip travel exceeds native coordinates")
	}
	result.Bounds, err = bounds.rect()
	if err != nil {
		return s, result, err
	}

	envelope := unionSliderItems(unionSliderItems(track, grip), bounds)
	envelope = unionSliderItems(envelope, grip.move(int64(childLength), 0))
	result.Footprint, err = envelope.rect()
	if err != nil {
		return s, result, err
	}
	result.ChildLength = childLength
	result.Items = make([]SliderItemPlacement, 0, len(placed))
	for _, item := range placed {
		r, e := item.rect.move(dx, dy+shift).rect()
		if e != nil {
			return s, SliderItemLayout{}, e
		}
		result.Items = append(result.Items, SliderItemPlacement{item.item, item.location, r})
	}
	return base, result, nil
}

func (s ScreenSlider) PreferredItemBox(items []SliderItem, metrics theme.SliderItemMetrics) (Rect, error) {
	if s.Vertical || s.Minimum > s.Maximum {
		return Rect{}, fmt.Errorf("unsupported slider item preferred profile")
	}
	if len(items) == 0 {
		return s.PreferredBox()
	}
	minimum := s.MinimumBox()
	request := max(int64(s.Metrics.Default[0]), int64(minimum[0])+min(500, int64(s.Maximum)-int64(s.Minimum)+1))
	if request <= 0 || request > math.MaxInt32 || minimum[1] <= 0 || minimum[1] > math.MaxInt32 {
		return Rect{}, fmt.Errorf("slider item preferred request exceeds native coordinates")
	}

	_, layout, err := s.InItemAllocation(Rect{Width: int32(request), Height: int32(minimum[1])}, items, metrics)
	if err != nil {
		return Rect{}, err
	}
	width := int64(layout.Footprint.Width) + int64(s.Metrics.Margin[0]) + int64(s.Metrics.Margin[2])
	height := int64(layout.Footprint.Height) + int64(s.Metrics.Margin[1]) + int64(s.Metrics.Margin[3])
	if width < 0 || width > math.MaxInt32 || height < 0 || height > math.MaxInt32 {
		return Rect{}, fmt.Errorf("slider item preferred footprint exceeds native coordinates")
	}
	return Rect{Width: int32(width), Height: int32(height)}, nil
}

func (s ScreenSlider) PointerBounds(raw int32, children *SliderItemLayout) (Rect, error) {
	if s.hit.Width <= 0 || s.hit.Height <= 0 {
		return Rect{}, fmt.Errorf("slider pointer bounds require allocated geometry")
	}
	from := func(r Rect) sliderItemRect {
		return sliderItemRect{int64(r.X), int64(r.Y), int64(r.X) + int64(r.Width) - 1, int64(r.Y) + int64(r.Height) - 1}
	}
	length := s.hit.Width
	if s.Vertical {
		length = s.hit.Height
	}
	bounds := unionSliderItems(from(s.track), from(s.Grip(raw)))
	if children != nil {
		if children.ChildLength < 1 {
			return Rect{}, fmt.Errorf("slider pointer bounds require the actual child length")
		}
		length = children.ChildLength
		bounds = unionSliderItems(bounds, from(children.Bounds))
	}
	first := from(s.grip)
	bounds = unionSliderItems(bounds, first)
	last := first.move(int64(length), 0)
	if s.Vertical {
		last = first.move(0, int64(length))
	}
	return unionSliderItems(bounds, last).rect()
}

func (layout SliderItemLayout) Navigate(current int32, forward bool) int32 {
	next, found := current, false
	for _, item := range layout.Items {
		value := item.Location
		if forward && value > current && (!found || value < next) ||
			!forward && value < current && (!found || value > next) {
			next, found = value, true
		}
	}
	return next
}
