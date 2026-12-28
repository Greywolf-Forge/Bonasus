package caption

import (
	"fmt"
	"image"
	"math"
)

type Outline struct {
	Code                 rune
	Mapped               bool
	Left, Width, Advance int
	GrayLeft, GrayWidth  int
	Gray                 []byte
}
type Mask struct {
	Code                 rune
	Left, Width, Advance int
	Alpha                []byte
}

func AlphaStrip(outlines []Outline, height int) ([]Mask, error) {
	if height <= 0 {
		return nil, fmt.Errorf("invalid GFont line height %d", height)
	}
	var cursor, extent int
	for _, g := range outlines {
		if g.Width < 0 || g.GrayWidth < 0 || g.GrayWidth > math.MaxInt/height || len(g.Gray) != g.GrayWidth*height {
			return nil, fmt.Errorf("invalid outline for %U", g.Code)
		}
		pen := cursor - g.Left
		extent = max(extent, cursor+g.Width, pen+g.Advance, pen+g.GrayLeft+g.GrayWidth)
		cursor += g.Width + 1
	}
	if extent > math.MaxInt/height {
		return nil, fmt.Errorf("GFont strip exceeds address space")
	}
	type passes struct{ white, blackInk uint8 }
	strip := make([]passes, extent*height)
	ramp := [17]int{0, 77, 104, 124, 140, 154, 167, 178, 189, 199, 208, 217, 225, 233, 240, 248, 255}
	cursor = 0
	for _, g := range outlines {
		pen := cursor - g.Left
		left, right := max(0, pen+min(0, g.Left)), pen+max(g.Advance, g.Left+g.Width)
		for x := left; x < right; x++ {
			for y := 0; y < height; y++ {
				strip[y*extent+x].blackInk = 0
			}
		}
		ink := pen + g.GrayLeft
		for y := 0; y < height; y++ {
			for x := max(0, -ink); x < g.GrayWidth; x++ {
				level := int(g.Gray[y*g.GrayWidth+x]) * 17 / 256
				if level < 2 {
					continue
				}
				p := &strip[y*extent+ink+x]
				p.white = uint8(255 - (255-int(p.white))*(255-ramp[level])/255)
				p.blackInk = uint8(255 - (255-int(p.blackInk))*ramp[16-level]/255)
			}
		}
		cursor += g.Width + 1
	}
	cursor = 0
	result := make([]Mask, 0, len(outlines))
	for _, g := range outlines {
		if g.Mapped {
			mask := Mask{Code: g.Code, Left: g.Left, Advance: g.Advance, Width: g.Width, Alpha: make([]byte, g.Width*height)}
			for y := 0; y < height; y++ {
				for x := 0; x < g.Width; x++ {
					p := strip[y*extent+cursor+x]

					white, black := float32(float32(p.white)*0.7), float32(float32(p.blackInk)*0.3)
					mask.Alpha[y*g.Width+x] = uint8(white + black)
				}
			}
			result = append(result, mask)
		}
		cursor += g.Width + 1
	}
	return result, nil
}

type Placement struct {
	Code                rune
	Left, Advance, Page int
	Region              image.Rectangle
}

func PackMasks(masks []Mask, height, limit int) ([]*image.NRGBA, []Placement, error) {
	if height <= 0 || height > limit {
		return nil, nil, fmt.Errorf("GFont line outside texture extent")
	}
	var total int64
	widest := 1
	for _, g := range masks {
		if g.Width < 0 || g.Width > limit || len(g.Alpha) != g.Width*height {
			return nil, nil, fmt.Errorf("invalid GFont cell %U", g.Code)
		}
		total += int64(g.Width) * int64(height)
		widest = max(widest, g.Width)
	}
	rowWidth := min(limit, max(widest, int(math.Ceil(math.Sqrt(float64(total))))))
	var x, y, page int
	extents := []image.Point{{1, height}}
	places := make([]Placement, 0, len(masks))
	for _, g := range masks {
		if x+g.Width > rowWidth {
			x, y = 0, y+height
		}
		if y+height > limit {
			page++
			x, y = 0, 0
			extents = append(extents, image.Pt(1, height))
		}
		region := image.Rect(x, y, x+g.Width, y+height)
		extents[page].X = max(extents[page].X, region.Max.X)
		extents[page].Y = max(extents[page].Y, region.Max.Y)
		places = append(places, Placement{g.Code, g.Left, g.Advance, page, region})
		x += g.Width
	}
	pages := make([]*image.NRGBA, len(extents))
	for i, size := range extents {
		pages[i] = image.NewNRGBA(image.Rectangle{Max: size})
	}
	for i, place := range places {
		g := masks[i]
		img := pages[place.Page]
		for y := 0; y < height; y++ {
			offset := img.PixOffset(place.Region.Min.X, place.Region.Min.Y+y)
			for x, alpha := range g.Alpha[y*g.Width : (y+1)*g.Width] {
				if alpha > 0 {
					dst := img.Pix[offset+x*4:][:4]
					dst[0], dst[1], dst[2], dst[3] = 255, 255, 255, alpha
				}
			}
		}
	}
	return pages, places, nil
}
