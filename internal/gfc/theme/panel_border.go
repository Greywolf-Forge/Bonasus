package theme

import (
	"fmt"
	"image"
)

type BorderPass struct {
	Bounds image.Rectangle
	Cuts   []image.Rectangle
	Layers []PanelLayer
}

func (s Style) borderLayers(group, state string) ([]PanelLayer, error) {
	key := "GFC_CtrlTheme_Bitmap_Control_Border_Skin_" + group + "_"
	for _, name := range []string{state, "Default"} {
		k := key + name
		_, exists, e := s.registry.find(s.Name, k)
		if e != nil {
			return nil, e
		}
		if exists {
			v, e := s.registry.resolve(s.Name, k)
			if e != nil {
				return nil, e
			}
			if v.kind != numberValue || v.name != "0" {
				return s.BitmapLayers(k)
			}
		}
		if name == "Default" {
			break
		}
	}
	return nil, nil
}

func borderInset(r image.Rectangle, m [4]int) image.Rectangle {
	return image.Rectangle{Min: r.Min.Add(image.Pt(m[0], m[1])), Max: r.Max.Sub(image.Pt(m[2], m[3]))}
}

func (g PanelTitleGeometry) BorderPasses(width, height, textWidth, textHeight int, state string) ([]BorderPass, error) {
	s := g.Border
	if s.Name == "" || g.EmptyBorder || width <= 0 || height <= 0 {
		return nil, nil
	}
	renderer, ok, e := s.registry.find(s.Name, "GFC_Control_Renderer_Control")
	if e != nil {
		return nil, e
	}
	if !ok || renderer.name != "GFC_CtrlTheme_Bitmap_Control_Border_Renderer_ControlStandard" {
		return nil, fmt.Errorf("unsupported border renderer %s", renderer.name)
	}
	flags, present, e := s.ControlFlags("GFC_Control_Flag_Transparent")
	if e != nil {
		return nil, fmt.Errorf("%s border control flags: %w", s.Name, e)
	}
	if !present {
		return nil, fmt.Errorf("%s border requires GFC_Control_Flag_Transparent", s.Name)
	}
	if flags&0x0c000000 != 0x04000000 {
		return nil, fmt.Errorf("%s border requires a background prefill", s.Name)
	}
	full := image.Rect(0, 0, width, height)
	m, extra := g.Margin, g.Extra
	var cut image.Rectangle
	if g.Label.Name != "" {
		x, y, w, h, e := g.TitleRegion(width, height)
		if e != nil {
			return nil, e
		}
		f, i := g.Frame, g.Inset
		cut = image.Rectangle{Min: image.Pt(x-f[0], y-f[1]), Max: image.Pt(x+min(w, textWidth)+f[2], y+min(h, textHeight)+f[3])}
		uTop, uBottom := cut.Min.Y-i[1], cut.Max.Y+i[3]
		switch g.Position {
		case "Center":
			full.Min.Y = uTop + (uBottom-uTop)/2 - m[1]/2 + 1
		case "Outside":
			full.Min.Y += uBottom - uTop
		}
		if g.Position != "Outside" {
			extra[1] += cut.Max.Y - m[1] - full.Min.Y
		}
	}
	inner := borderInset(full, m)
	content := borderInset(inner, extra)
	var cmds []BorderPass
	add := func(group string, rect image.Rectangle, indent bool) error {
		if rect.Empty() {
			return nil
		}
		layers, e := s.borderLayers(group, state)
		if e != nil || len(layers) == 0 {
			return e
		}
		pass := BorderPass{Bounds: rect, Layers: layers}
		if !cut.Empty() {
			pass.Cuts = append(pass.Cuts, cut)
		}
		if indent && !content.Empty() {
			pass.Cuts = append(pass.Cuts, content)
		}
		cmds = append(cmds, pass)
		return nil
	}
	if inner != content {
		if e := add("Indent", inner, true); e != nil {
			return nil, e
		}
	}
	if e := add("Full", full, false); e != nil {
		return nil, e
	}
	corners := [4]string{}
	for i, name := range []string{"TopLeftCorner", "TopRightCorner", "BottomLeftCorner", "BottomRightCorner"} {
		v, e := s.registry.resolve(s.Name, "GFC_CtrlTheme_Bitmap_Control_Border_SkinId_"+name)
		if e != nil {
			return nil, e
		}
		if v.kind == numberValue && v.name == "0" {
			continue
		}
		names, e := atoms(v, "GPropertyId")
		if e != nil || len(names) != 1 {
			return nil, fmt.Errorf("%s invalid corner assignment %s", s.Name, name)
		}
		corners[i] = names[0]
	}
	edge := "GFC_CtrlTheme_Bitmap_Control_Border_SkinId_Flag_"
	tl, tr, bl, br := corners[0], corners[1], corners[2], corners[3]
	top, bottom, left, right := full, full, full, full
	top.Max.Y = inner.Min.Y
	bottom.Min.Y = inner.Max.Y
	left.Min.Y, left.Max.Y, left.Max.X = inner.Min.Y, inner.Max.Y, inner.Min.X
	right.Min.Y, right.Max.Y, right.Min.X = inner.Min.Y, inner.Max.Y, inner.Max.X
	if tl != "" && tl != edge+"Top" {
		top.Min.X += m[0]
	}
	if tr != "" && tr != edge+"Top" {
		top.Max.X -= m[2]
	}
	if tl == edge+"Left" {
		left.Min.Y -= m[1]
	}
	if bl == edge+"Left" {
		left.Max.Y += m[3]
	}
	if tr == edge+"Right" {
		right.Min.Y -= m[1]
	}
	if br == edge+"Right" {
		right.Max.Y += m[3]
	}
	if bl != "" && bl != edge+"Bottom" {
		bottom.Min.X += m[0]
	}
	if br != "" && br != edge+"Bottom" {
		bottom.Max.X -= m[2]
	}
	for _, x := range []struct {
		name string
		rect image.Rectangle
	}{{"Top", top}, {"Left", left}, {"Right", right}, {"Bottom", bottom}} {
		if e := add(x.name, x.rect, false); e != nil {
			return nil, e
		}
	}
	return cmds, nil
}
