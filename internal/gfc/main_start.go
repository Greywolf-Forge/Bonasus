package gfc

import (
	"fmt"
	"math"
)

type MainStartContent struct {
	Preferred, Minimum [2]int32
}

type MainStartMetrics struct {
	Border       [4]int32
	Default      [2]int32
	FooterHeight int32

	LeftFrame, RightFrame, HSpacing, VSpacing int32
}

type MainStartLayout struct {
	Panel, Footer, BackColumn, Back Rect
	Rows                            []Rect
}

func LayoutMainStart(width, height int32, m MainStartMetrics, rows []MainStartContent, back MainStartContent) (MainStartLayout, error) {
	var result MainStartLayout
	if err := validateMenuMetrics(width, height, m); err != nil {
		return result, err
	}
	hBorder := int64(m.Border[0]) + int64(m.Border[2])
	vBorder := int64(m.Border[1]) + int64(m.Border[3])
	rowExtra := menuArrowWidth(m.LeftFrame, 3, 20) + menuArrowWidth(m.RightFrame, 3, 20)
	firstY := int64(height/2) - 50 + int64(m.VSpacing)
	rowY := firstY + 20
	var rowWidth int64
	result.Rows = make([]Rect, len(rows))
	for i, text := range rows {
		if !validMenuContent(text) {
			return MainStartLayout{}, fmt.Errorf("negative MainStart content query at row %d", i)
		}
		w := max(int64(m.Default[0]), int64(text.Preferred[0])+hBorder+rowExtra)
		h := max(int64(m.Default[1]), int64(text.Preferred[1])+vBorder)
		r, err := menuRect(0, rowY, w, h)
		if err != nil {
			return MainStartLayout{}, err
		}
		result.Rows[i] = r
		rowY += h
		if i+1 < len(rows) {
			rowY += int64(m.VSpacing)
		}
		rowWidth = max(rowWidth, w)
	}
	panelWidth := rowWidth + 60

	panelX := int64(0)
	if panelWidth < int64(width) {
		panelX = int64(width/2) - panelWidth/2
	}
	var err error
	result.Panel, err = menuRect(panelX, firstY, min(int64(width), panelWidth), min(max(int64(0), int64(height)-firstY), rowY+20-firstY))
	if err != nil {
		return MainStartLayout{}, err
	}
	for i := range result.Rows {
		result.Rows[i].X = int32(panelX + 30)

		result.Rows[i].Width = int32(rowWidth)
	}
	footer, err := LayoutMenuFooter(width, height, m, back, nil)
	result.Footer, result.BackColumn, result.Back = footer.Bar, footer.BackColumn, footer.Back
	return result, err
}

func validateMenuMetrics(width, height int32, m MainStartMetrics) error {
	if width <= 0 || height <= 0 || m.LeftFrame < 0 || m.RightFrame < 0 || m.HSpacing < 0 || m.VSpacing < 0 {
		return fmt.Errorf("invalid MainStart client or arrow bank")
	}
	for _, field := range m.Border {
		if field < 0 {
			return fmt.Errorf("negative MainStart button border")
		}
	}
	if m.Default[0] < 0 || m.Default[1] < 0 {
		return fmt.Errorf("negative MainStart button default")
	}
	return nil
}

func menuArrowWidth(width int32, repeat, pad int64) int64 {
	if width == 0 {
		return 0
	}
	return repeat*int64(width) + pad
}

func menuRect(x, y, w, h int64) (Rect, error) {
	if x < math.MinInt32 || y < math.MinInt32 || w < 0 || h < 0 || w > math.MaxInt32 || h > math.MaxInt32 || x > math.MaxInt32 || y > math.MaxInt32 || x+w-1 > math.MaxInt32 || y+h-1 > math.MaxInt32 {
		return Rect{}, fmt.Errorf("MainStart rectangle outside GFC coordinates")
	}
	return Rect{int32(x), int32(y), int32(w), int32(h)}, nil
}
func validMenuContent(v MainStartContent) bool {
	return v.Preferred[0] >= 0 && v.Preferred[1] >= 0 && v.Minimum[0] >= 0 && v.Minimum[1] >= 0
}

type MenuFooter struct{ Bar, BackColumn, Back, Next Rect }

func LayoutMenuFooter(width, height int32, m MainStartMetrics, back MainStartContent, next *MainStartContent) (out MenuFooter, err error) {
	if err = validateMenuMetrics(width, height, m); err != nil {
		return out, err
	}
	const topMargin, bottomMargin = 14, 8
	barHeight := int64(m.FooterHeight)
	if barHeight == 0 {
		barHeight = 52
	}
	if barHeight <= topMargin+bottomMargin {
		return out, fmt.Errorf("menu footer too short for its margins")
	}
	out.Bar, err = menuRect(0, int64(height)-barHeight, int64(width), barHeight)
	if err != nil {
		return out, err
	}
	var columns [3]BoxMeasure
	for i := range columns {
		columns[i] = BoxMeasure{Maximum: math.MaxInt32, Weight: 0x21, Expand: true}
	}
	items := [3]*MainStartContent{&back, nil, next}
	hBorder := int64(m.Border[0]) + int64(m.Border[2])
	vBorder := int64(m.Border[1]) + int64(m.Border[3])
	var required int64
	footHeight := barHeight - topMargin - bottomMargin
	for col, text := range items {
		if text == nil {
			continue
		}
		if !validMenuContent(*text) {
			return out, fmt.Errorf("negative menu footer content query")
		}
		frame := m.RightFrame
		if col == 2 {
			frame = m.LeftFrame
		}
		extra := hBorder + menuArrowWidth(frame, 1, 6)
		minimum := int64(text.Minimum[0]) + extra
		preferred := max(int64(m.Default[0]), int64(text.Preferred[0])+extra)
		if minimum > math.MaxInt32 || preferred > math.MaxInt32 {
			return out, fmt.Errorf("menu footer caption exceeds GFC coordinates")
		}
		columns[col].Minimum = int32(minimum)
		columns[col].Preferred = int32(preferred)
		required += minimum
		footHeight = max(footHeight, int64(text.Minimum[1])+vBorder)
	}
	available := max(required, int64(width)-40-2*int64(m.HSpacing))
	if available > math.MaxInt32 {
		return out, fmt.Errorf("menu footer exceeds GFC coordinates")
	}
	sizes, err := AllocateBoxAxis(columns[:], int32(available))
	if err != nil {
		return out, err
	}
	top := int64(out.Bar.Y) + topMargin
	out.BackColumn, err = menuRect(20, top, int64(sizes[0]), footHeight)
	if err != nil {
		return out, err
	}
	for col, text := range items {
		if text == nil {
			continue
		}
		w := int64(max(columns[col].Minimum, min(columns[col].Preferred, sizes[col])))
		preferred := max(int64(m.Default[1]), int64(text.Preferred[1])+vBorder)
		h := max(int64(text.Minimum[1])+vBorder, min(preferred, footHeight))
		y := top
		if preferred < footHeight {
			y += footHeight/2 - h/2
		}
		x := int64(20)
		dest := &out.Back
		if col == 2 {
			x += available + 2*int64(m.HSpacing) - w
			dest = &out.Next
		}
		*dest, err = menuRect(x, y, w, h)
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

func MapSelectorPanel(width, height int32) Rect {
	return SetupPanel([2]int32{850, 569}, width, height)
}

func SetupPanel(size [2]int32, width, height int32) Rect {
	return Rect{X: width/2 - size[0]/2, Y: height/2 - size[1]/2, Width: size[0], Height: size[1]}
}
