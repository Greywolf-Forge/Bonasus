package theme

import (
	"fmt"
	"image"
	"reflect"
	"slices"
)

const tabBitmap = "GFC_CtrlTheme_Bitmap_Control_Tab_"

type TabPaint struct {
	Style                    Style
	Minimum                  [2]int
	FrameMargin, FrameExtent [4]int
	Begin, End               int
	Stretch                  bool
	Fonts                    [2]FontFace
	arrows                   *tabArrows
	Items                    [4]TabItemPaint
}
type tabArrows struct {
	indent, edge, sibling, lift int
	size                        [2][2]int
	backgrounds                 [2]ButtonBackgrounds
}
type TabItemPaint struct {
	minCut, minVisible [2]int
	clip               [2][4]int
	endCut             map[string][]PanelLayer
	Size, Extent       [2][4]int
	full, frame        map[string][]PanelLayer
}
type TabItemState struct {
	Selected, Hover, Pressed, ItemDisabled, Disabled, Inactive, Focus bool
}
type TabGeometry struct {
	Strip            int
	Client, Frame    image.Rectangle
	Headers, Texts   []image.Rectangle
	First, LastFirst int
	Arrows           [2]image.Rectangle
	CutIndex         int
}

func (s Style) TopTabPaint() (p TabPaint, err error) {
	p.Style = s
	fail := func(why string) (TabPaint, error) {
		return TabPaint{}, fmt.Errorf("tab %s: %s", s.Name, why)
	}
	if s.registry == nil {
		return fail("no active theme")
	}
	for key, want := range map[string]string{
		"GFC_Control_Renderer_Control":   "GFC_CtrlTheme_Bitmap_Control_Tab_Renderer_Control",
		"GFC_Control_Update_ChildLayout": "GFC_CtrlTheme_Bitmap_Control_Tab_Update_ChildLayout",
		"GFC_Control_Tab_Renderer_Item":  "GFC_CtrlTheme_Bitmap_Control_Tab_Renderer_Item",
		"GFC_Control_Tab_Renderer_Text":  "GFC_CtrlTheme_Bitmap_Control_Tab_Renderer_Text",
	} {
		got, ok, e := s.registry.find(s.Name, key)
		if e != nil {
			return p, e
		}
		if !ok || got.name != want {
			return fail("unsupported " + key)
		}
	}
	flags := func(key string) ([]string, error) {
		v, e := s.registry.resolve(s.Name, "GFC_Control_Tab_Flag_"+key)
		if e != nil {
			return nil, e
		}
		if v.kind == numberValue && v.name == "0" {
			return nil, nil
		}
		a, e := atoms(v, "GFlags")
		if e != nil || len(a) < 1 || a[0] != "GTabCtrl" {
			return nil, fmt.Errorf("invalid Tab %s flags", key)
		}
		return a[1:], nil
	}
	for key, want := range map[string]string{
		"Align": "GFC_CF_TAB_ALIGN_BEGIN", "SingleLine": "GFC_CF_TAB_SINGLELINE",
		"Item_VAlign": "GFC_CF_TAB_ITEM_VCENTER", "Item_HAlign": "GFC_CF_TAB_ITEM_HCENTER",
		"Item_VTextAlign": "GFC_CF_TAB_ITEM_TEXT_VCENTER", "Item_HTextAlign": "GFC_CF_TAB_ITEM_TEXT_RIGHT",
	} {
		a, e := flags(key)
		if e != nil {
			return p, e
		}
		if !slices.Equal(a, []string{want}) {
			return fail("unsupported " + key)
		}
	}
	for _, key := range []string{"SwitchLevels", "NoArrowHide", "Focus"} {
		a, e := flags(key)
		if e != nil {
			return p, e
		}
		if len(a) != 0 {
			return fail("unsupported " + key)
		}
	}
	a, e := flags("SingleLineStretch")
	if e != nil {
		return p, e
	}
	if len(a) > 0 {
		if !slices.Equal(a, []string{"GFC_CF_TAB_SINGLELINE_STRETCH"}) {
			return fail("unsupported SingleLineStretch")
		}
		p.Stretch = true
	}

	for _, key := range []string{"Orientation", "Frame"} {
		if _, ok, e := s.registry.find(s.Name, "GFC_Control_Tab_Flag_"+key); e != nil {
			return p, e
		} else if ok {
			a, e := flags(key)
			if e != nil {
				return p, e
			}
			if len(a) > 0 {
				return fail("explicit " + key + " outside the factory profile")
			}
		}
	}
	readInt := func(key string) (int, error) {
		v, e := s.registry.resolve(s.Name, "GFC_Control_Tab_Size_Top_"+key)
		if e != nil {
			return 0, e
		}
		return integer(v)
	}
	readMargin := func(key string) ([4]int, error) {
		v, e := s.registry.resolve(s.Name, "GFC_Control_Tab_Size_Top_"+key)
		if e != nil {
			return [4]int{}, e
		}
		return margin(v)
	}
	size := func(key string) ([2]int, error) {
		v, e := s.registry.resolve(s.Name, "GFC_Control_Tab_Size_Top_"+key)
		if e != nil {
			return [2]int{}, e
		}
		a, e := vector(v, "GSize", 2)
		if e != nil {
			return [2]int{}, e
		}
		var out [2]int
		for i := range out {
			out[i], e = integer(a[i])
			if e != nil {
				return out, e
			}
		}
		return out, nil
	}
	p.Minimum, err = size("FlatMin")
	if err != nil {
		return p, err
	}
	diagonal, err := size("DiagonalMin")
	if err != nil {
		return p, err
	}
	if diagonal != p.Minimum {
		return fail("distinct flat/diagonal minimum")
	}
	p.FrameMargin, err = readMargin("FrameMargin")
	if err != nil {
		return p, err
	}
	p.FrameExtent, err = readMargin("FrameExtent")
	if err != nil {
		return p, err
	}
	p.Begin, err = readInt("Begin_Indent")
	if err != nil {
		return p, err
	}
	p.End, err = readInt("End_Indent")
	if err != nil {
		return p, err
	}
	direction, err := flags("Arrow")
	if err != nil {
		return p, err
	}
	if !slices.Equal(direction, []string{"GFC_CF_TAB_ARROW_END"}) {
		return fail("unsupported Arrow")
	}
	order, err := s.registry.resolve(s.Name, "GFC_Control_Tab_Size_Top_End_Arrow_Order")
	if err != nil {
		return p, err
	}
	ids, err := atoms(order, "GFlags")
	if err != nil || !slices.Equal(ids, []string{"GTabCtrlArrowButton", "GFC_TAB_ARROW_ORDER_HNORMAL"}) {
		return fail("unsupported end arrow order")
	}
	arrows := &tabArrows{}
	for key, dst := range map[string]*int{"Indent": &arrows.indent, "EdgeSpace": &arrows.edge, "SiblingSpace": &arrows.sibling, "LiftSpace": &arrows.lift} {
		*dst, err = readInt("End_Arrow_" + key)
		if err != nil {
			return p, err
		}
	}
	for i, key := range []string{"Prev", "Next"} {
		arrows.size[i], err = size("End_Arrow_" + key)
		if err != nil {
			return p, err
		}
		if arrows.size[i][0] <= 0 || arrows.size[i][1] <= 0 {
			return fail("invalid arrow size")
		}
		button, e := s.reference("GFC_Control_Tab_StyleId_" + [2]string{"LeftButton", "RightButton"}[i])
		if e != nil {
			return p, e
		}
		arrows.backgrounds[i], err = button.ButtonBackgrounds()
		if err != nil {
			return p, err
		}
	}
	p.arrows = arrows
	for i, state := range []string{"Default", "Select"} {
		p.Fonts[i], err = s.registry.fontFace(s.Name, "GFC_Control_Tab_Font_"+state)
		if err != nil {
			return p, err
		}
	}
	for i, role := range []string{"Single", "First", "Middle", "Last"} {
		p.Items[i], err = s.tabItemPaint(role)
		if err != nil {
			return p, err
		}

		for _, edge := range []string{"BeginEdge", "EndEdge", "TwoEdge"} {
			other, e := s.tabItemPaint(role + edge)
			if e != nil {
				return p, e
			}
			if !reflect.DeepEqual(p.Items[i], other) {
				return fail("distinct " + role + edge + " skin/metrics")
			}
		}
	}
	return p, nil
}
func (s Style) tabItemPaint(role string) (p TabItemPaint, err error) {
	key := tabBitmap + "SkinStyle_Top_Begin_BaseLevel_" + role
	v, err := s.registry.resolve(s.Name, key)
	if err != nil {
		return p, err
	}
	if v.kind != styleRef {
		return p, fmt.Errorf("%s is not a scoped Tab style", key)
	}
	st, err := s.registry.Lookup(v.name)
	if err != nil {
		return p, err
	}
	if st == nil {
		return p, fmt.Errorf("missing scoped Tab style %s", v.name)
	}
	for i, state := range []string{"Default", "Select"} {
		for name, dst := range map[string]*int{"SkinMinCutOffAmount": &p.minCut[i], "SkinMinCutSize": &p.minVisible[i]} {
			raw, e := st.registry.resolve(st.Name, tabBitmap+"Size_"+name+"_"+state)
			if e != nil {
				return p, e
			}
			*dst, e = integer(raw)
			if e != nil {
				return p, e
			}
			if *dst < 0 {
				return p, fmt.Errorf("negative Tab %s", name)
			}
		}
		for _, field := range []struct {
			name string
			out  *[4]int
		}{
			{"SkinSizeExtent", &p.Size[i]}, {"SkinExtent", &p.Extent[i]}, {"EndCut_ClipMargin", &p.clip[i]},
		} {
			raw, e := st.registry.resolve(st.Name, tabBitmap+"Size_"+field.name+"_"+state)
			if e != nil {
				return p, e
			}

			parts, e := vector(raw, "GRectMargin", 4)
			if e != nil {
				return p, e
			}
			for j, part := range parts {
				(*field.out)[j], e = integer(part)
				if e != nil {
					return p, e
				}
			}
		}
	}
	p.endCut = make(map[string][]PanelLayer)
	p.full = make(map[string][]PanelLayer)
	p.frame = make(map[string][]PanelLayer)
	for _, state := range tabItemStates {
		for _, suffix := range []string{"", "Disable", "Winoff", "WinoffDisable"} {
			layers, e := st.tabLayers("Full", state, suffix)
			if e != nil {
				return p, e
			}
			p.full[state+suffix] = layers
			p.endCut[state+suffix], err = st.tabLayers("EndCut", state, suffix)
			if err != nil {
				return p, err
			}
		}
	}
	for _, state := range []string{"Default", "Disable", "Winoff", "WinoffDisable"} {
		p.frame[state], err = st.BitmapLayers(tabBitmap + "Skin_Frame_" + state)
		if err != nil {
			return p, err
		}
	}
	return p, nil
}

var tabItemStates = []string{"Default", "Press", "Rollover", "Itemdisable", "Select", "SelectPress", "SelectRollover", "SelectItemdisable", "SelectFocus", "SelectFocusRollover"}

func (s Style) tabLayers(part, state, suffix string) ([]PanelLayer, error) {
	names := []string{suffix}
	switch suffix {
	case "WinoffDisable":
		names = append(names, "Disable", "Winoff", "")
	case "Winoff", "Disable":
		names = append(names, "")
	}
	for _, tail := range names {
		name := state
		if tail != "" {
			name = tail
			if state != "Default" {
				name += state
			}
		}
		key := tabBitmap + "Skin_" + part + "_" + name
		_, ok, e := s.registry.find(s.Name, key)
		if e != nil {
			return nil, e
		}
		if ok {
			return s.BitmapLayers(key)
		}
	}
	return nil, fmt.Errorf("missing Tab %s %s%s", part, state, suffix)
}
func (v TabItemState) skinKey() string {
	k := 0
	if v.ItemDisabled {
		k = 3
	} else if v.Pressed {
		k = 1
	} else if v.Hover && !v.Disabled {
		k = 2
	}
	if v.Selected {
		if v.Focus && !v.ItemDisabled {
			k = 8
			if v.Hover && !v.Disabled {
				k = 9
			}
		} else {
			k += 4
		}
	}
	state := tabItemStates[k]
	if v.Inactive {
		state += "Winoff"
	}
	if v.Disabled {
		state += "Disable"
	}
	return state
}
func (p TabItemPaint) Layers(v TabItemState) []PanelLayer { return p.full[v.skinKey()] }
func (p TabItemPaint) FrameLayers(disabled, inactive bool) []PanelLayer {
	state := "Default"
	if inactive {
		state = "Winoff"
	}
	if disabled {
		if inactive {
			state += "Disable"
		} else {
			state = "Disable"
		}
	}
	return p.frame[state]
}
func (p TabPaint) Item(index, count int) TabItemPaint {
	role := 2
	if count == 1 {
		role = 0
	} else if index == 0 {
		role = 1
	} else if index == count-1 {
		role = 3
	}
	return p.Items[role]
}
func (p TabPaint) Caption(v TabItemState) (c PanelTitleCaption, err error) {
	face := 0
	state := "Default"
	if v.Selected {
		face = 1
		state = "Select"
	}
	if v.ItemDisabled || v.Disabled {
		state = "Disable"
		if v.Selected {
			state += "Select"
		}
	} else if v.Hover {
		if v.Selected {
			state = "SelectRollover"
		} else {
			state = "Rollover"
		}
	}
	if v.Inactive {
		if state == "Default" {
			state = "Winoff"
		} else {
			state = "Winoff" + state
		}
	}
	c.Face = p.Fonts[face]
	c.Foreground, err = p.Style.Color("GFC_Control_Tab_Color_Text_" + state)
	if err != nil {
		return
	}
	c.Shadow, err = p.Style.Color("GFC_Control_Tab_Color_TextShadow_" + state)
	if err != nil {
		return
	}
	c.ShadowDraw, err = p.Style.captionShadow("GFC_Control_Tab_Combine_TextShadow_" + state + "_Dest")
	return
}

func (p TabItemPaint) EndCut(v TabItemState) ([]PanelLayer, [4]int) {
	i := 0
	if v.Selected {
		i = 1
	}
	return p.endCut[v.skinKey()], p.clip[i]
}
func (p TabPaint) ArrowLayers(next bool, state string) ([]PanelLayer, error) {
	if p.arrows == nil {
		return nil, fmt.Errorf("missing Tab arrows")
	}
	i := 0
	if next {
		i++
	}
	return p.arrows.backgrounds[i].Resolve(state, state == "Rollover")
}

func (p TabPaint) Geometry(width, height, selected int, measured [][2][2]int) (g TabGeometry, err error) {
	return p.Layout(width, height, selected, measured, 0, true)
}

func (p TabPaint) Layout(width, height, selected int, measured [][2][2]int, first int, reveal bool) (g TabGeometry, err error) {
	if width < 0 || height < 0 {
		return g, fmt.Errorf("negative Tab bounds")
	}
	count := len(measured)
	heights := [2]int{max(0, p.Minimum[1]), max(0, p.Minimum[1])}
	advances := make([]int, count)
	top, left, right, total := 0, 0, 0, 0
	for i, m := range measured {
		item := p.Item(i, count)
		for state := range 2 {
			z, e := item.Size[state], item.Extent[state]
			if m[state][0] < 0 || m[state][1] < 0 {
				return g, fmt.Errorf("negative Tab text measure")
			}
			heights[state] = max(heights[state], m[state][1]+z[1]+z[3])
			top = max(top, e[1])
			if i == 0 {
				left = max(left, e[0])
			}
			if i == count-1 {
				right = max(right, e[2])
			}
		}
		state := 0
		if i == selected {
			state = 1
		}
		z := item.Size[state]
		advances[i] = max(p.Minimum[0], m[state][0]+z[0]+z[2])
		total += advances[i]
	}
	if count > 0 {
		g.Strip = top + max(heights[0], heights[1])
	}
	available := max(0, width-p.Begin-p.End)
	q, r := 0, 0
	if count > 0 && total+left+right > available {
		a := p.arrows
		if a == nil {
			return g, fmt.Errorf("Tab overflow requires end arrows")
		}
		available = max(0, width-p.Begin-a.indent)
		x := width - a.edge
		for i := 1; i >= 0; i-- {
			dim := a.size[i]
			y := g.Strip - a.lift
			g.Arrows[i] = image.Rect(x-dim[0], y-dim[1], x, y)
			x -= dim[0] + a.sibling
		}

		suffix := func(end int) int {
			start := end
			used := advances[end] + right
			for start > 0 && used+advances[start-1]+left <= available {
				start--
				used += advances[start]
			}
			return start
		}
		g.LastFirst = suffix(count - 1)
		g.First = min(max(0, first), g.LastFirst)
		if reveal && selected >= 0 && selected < count {
			g.First = min(g.LastFirst, max(suffix(selected), min(selected, g.First)))
		}
	} else if p.Stretch && count > 0 {
		extra := available - total - left - right
		q, r = extra/count, extra%count
	}
	cursor := p.Begin + left
	g.Headers = make([]image.Rectangle, count)
	g.Texts = make([]image.Rectangle, count)
	for i := g.First; i < count; i++ {
		m := measured[i]
		state := 0
		if i == selected {
			state = 1
		}
		item := p.Item(i, count)
		z, e := item.Size[state], item.Extent[state]
		advance := advances[i] + q
		if i < r {
			advance++
		}
		outer := image.Rect(cursor-e[0], g.Strip-heights[state]-e[1], cursor+advance+e[2], g.Strip+e[3])
		if limit := p.Begin + available; outer.Max.X > limit && !g.Arrows[1].Empty() {
			end := min(limit, outer.Max.X-item.minCut[state])
			if end <= outer.Min.X || end-outer.Min.X < item.minVisible[state] {
				break
			}
			outer.Max.X = end
			g.CutIndex = i + 1
		}
		g.Headers[i] = outer

		x := cursor + z[0] + (advance-z[0]-z[2]-m[state][0]+1)/2
		y := g.Strip - heights[state] + z[1] + (heights[state]-z[1]-z[3]-m[state][1]+1)/2
		g.Texts[i] = image.Rect(x, y, x+m[state][0], y+m[state][1])
		if g.CutIndex != 0 {
			break
		}
		cursor += advance
	}
	f, m := p.FrameExtent, p.FrameMargin
	g.Client = image.Rect(f[0]+m[0], max(g.Strip, f[1])+m[1], width-f[2]-m[2], height-f[3]-m[3])
	g.Frame = image.Rect(0, max(0, g.Strip-f[1]), width, height)
	return g, nil
}
func (g TabGeometry) Hit(x, y, selected int) int {
	point := image.Pt(x, y)
	hit := func(i int) bool {
		r := g.Headers[i]

		r.Max.Y = max(r.Max.Y, g.Strip)
		return point.In(r)
	}
	if selected >= 0 && selected < len(g.Headers) && hit(selected) {
		return selected
	}

	for i := len(g.Headers) - 1; i >= 0; i-- {
		if i != selected && hit(i) {
			return i
		}
	}
	return -1
}
