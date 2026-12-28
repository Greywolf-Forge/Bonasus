package theme

import (
	"fmt"
	"image"
	"math"
)

type ButtonAttachment struct {
	Content              ButtonContent
	Minimum, ImageSize   [2]int
	Horizontal, Vertical string
}

func (s Style) AttachedButton() (g ButtonAttachment, err error) {
	if g.Content, err = s.ButtonContent(); err != nil {
		return g, err
	}
	minimum, err := s.buttonDefault()
	if err != nil {
		return g, err
	}
	g.Minimum = [2]int{int(minimum[0]), int(minimum[1])}
	if g.Horizontal, err = s.buttonFlag("HAlign"); err != nil {
		return g, err
	}
	if g.Vertical, err = s.buttonFlag("VAlign"); err != nil {
		return g, err
	}

	if g.Horizontal == "" {
		g.Horizontal = "GFC_CF_BUTTON_HCENTER"
	}
	if g.Vertical == "" {
		g.Vertical = "GFC_CF_BUTTON_VCENTER"
	}
	switch g.Horizontal {
	case "GFC_CF_BUTTON_LEFT", "GFC_CF_BUTTON_RIGHT", "GFC_CF_BUTTON_HCENTER":
	default:
		return g, fmt.Errorf("unsupported attached button HAlign %s", g.Horizontal)
	}
	switch g.Vertical {
	case "GFC_CF_BUTTON_TOP", "GFC_CF_BUTTON_BOTTOM", "GFC_CF_BUTTON_VCENTER":
	default:
		return g, fmt.Errorf("unsupported attached button VAlign %s", g.Vertical)
	}
	v, err := s.registry.resolve(s.Name, "GFC_Control_Button_Size_Image")
	if err != nil {
		return g, err
	}
	a, err := vector(v, "GSize", 2)
	if err != nil {
		return g, err
	}
	for i := range g.ImageSize {
		g.ImageSize[i], err = integer(a[i])
		if err != nil || g.ImageSize[i] < math.MinInt32 || g.ImageSize[i] > math.MaxInt32 {
			return g, fmt.Errorf("invalid button image size on %s", s.Name)
		}
	}
	return g, nil
}

func (g ButtonAttachment) Preferred(content image.Point) (image.Point, error) {
	out := image.Point{}
	for i, n := range []int{content.X, content.Y} {
		n += g.Content.Border[i] + g.Content.Border[i+2] + g.Content.Extra[i] + g.Content.Extra[i+2]
		n = max(g.Minimum[i], n)
		if n < 0 || n > math.MaxInt32 {
			return out, fmt.Errorf("attached button preferred extent outside GFC coordinates")
		}
		if i == 0 {
			out.X = n
		} else {
			out.Y = n
		}
	}
	return out, nil
}

func (g ButtonAttachment) Place(size, content image.Point, text, down bool) (clip, body image.Rectangle, err error) {
	c := g.Content
	clip = image.Rect(c.Extra[0], c.Extra[1], size.X-c.Extra[2], size.Y-c.Extra[3])
	left, top := c.Border[0]+c.Extra[0], c.Border[1]+c.Extra[1]
	width := size.X - left - c.Border[2] - c.Extra[2]
	height := size.Y - top - c.Border[3] - c.Extra[3]
	p := image.Pt(left, top)
	switch g.Horizontal {
	case "GFC_CF_BUTTON_LEFT":
		p.X += c.ContentOffset.X
	case "GFC_CF_BUTTON_RIGHT":
		p.X += width - content.X - c.ContentOffset.X
	case "GFC_CF_BUTTON_HCENTER":
		p.X += width/2 - content.X/2
	default:
		return clip, body, fmt.Errorf("invalid attached button horizontal alignment")
	}
	switch g.Vertical {
	case "GFC_CF_BUTTON_TOP":
		p.Y += c.ContentOffset.Y
	case "GFC_CF_BUTTON_BOTTOM":
		p.Y += height - content.Y - c.ContentOffset.Y
	case "GFC_CF_BUTTON_VCENTER":
		p.Y += (height+1)/2 - (content.Y+1)/2
	default:
		return clip, body, fmt.Errorf("invalid attached button vertical alignment")
	}
	if text {
		p = p.Add(c.TextOffset)
	}
	if down {
		if text {
			p = p.Add(c.PressText)
		} else {
			p = p.Add(c.PressImage)
		}
	}
	body = image.Rectangle{Min: p, Max: p.Add(content)}
	for _, n := range []int{clip.Min.X, clip.Min.Y, clip.Max.X, clip.Max.Y, body.Min.X, body.Min.Y, body.Max.X, body.Max.Y} {
		if n < math.MinInt32 || n > math.MaxInt32 {
			return clip, body, fmt.Errorf("attached button placement outside GFC coordinates")
		}
	}
	return clip, body, nil
}
