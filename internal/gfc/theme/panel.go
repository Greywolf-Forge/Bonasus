package theme

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
)

type PanelLayer struct {
	Namespace, Path                        string
	Columns, Rows, Column, Row             int
	Margin, Indent                         [4]int
	Modulate                               [4]uint8
	factorMask                             uint8
	Center, Sides                          BitmapMode
	Clip                                   BitmapClip
	HiddenSides, Add, Overwrite, SignedRGB bool
	EmptyLeft, EmptyRight                  bool
	VFixedCenterLeft, VFixedCenterRight    bool
}

type BitmapMode uint8

const (
	BitmapFixed BitmapMode = iota
	BitmapTile
	BitmapScale
	BitmapBilinear
	BitmapFill
	BitmapEmpty

	BitmapHBilinearVTile
)

type BitmapClip uint8

const (
	ClipCut BitmapClip = iota
	ClipScale
	ClipBilinear
)

func bitmapSections(flags []string) (center, sides BitmapMode, clip BitmapClip, hidden bool, err error) {
	var c, s uint8
	for _, flag := range flags {
		switch flag {
		case "GFC_BITMAPSKIN_CENTER_FIXED", "GFC_BITMAPSKIN_SIDES_SCALE", "GFC_BITMAPSKIN_BACKCAPS_RECT", "GFC_BITMAPSKIN_BACKCAPS_REGION", "GFC_BITMAPSKIN_BACKCAPS_PARTIAL":
		case "GFC_BITMAPSKIN_CENTER_TILE":
			c |= 1
		case "GFC_BITMAPSKIN_CENTER_SCALE":
			c |= 2
		case "GFC_BITMAPSKIN_CENTER_BILINEAR":
			c |= 3
		case "GFC_BITMAPSKIN_CENTER_FILL":
			c |= 4
		case "GFC_BITMAPSKIN_CENTER_EMPTY":
			c |= 5
		case "GFC_BITMAPSKIN_SIDES_BILINEAR":
			s |= 1
		case "GFC_BITMAPSKIN_SIDES_TILE":
			s |= 2
		case "GFC_BITMAPSKIN_SIDES_FILL":
			s |= 3
		case "GFC_BITMAPSKIN_SIDES_EMPTY":
			s |= 4
		case "GFC_BITMAPSKIN_CLIP_CUT":
		case "GFC_BITMAPSKIN_CLIP_SCALE":
			clip |= ClipScale
		case "GFC_BITMAPSKIN_CLIP_BILINEAR":
			clip |= ClipBilinear
		case "GFC_BITMAPSKIN_SIDES_NOTVISIBLE":
			hidden = true
		default:
			return 0, 0, 0, false, fmt.Errorf("unknown bitmap layer flag %s", flag)
		}
	}
	sideModes := [...]BitmapMode{BitmapScale, BitmapBilinear, BitmapTile, BitmapFill, BitmapEmpty}
	if clip > ClipBilinear {
		return 0, 0, 0, false, fmt.Errorf("unsupported bitmap clip policy %d", clip)
	}
	if c > uint8(BitmapEmpty) || int(s) >= len(sideModes) || sideModes[s] == BitmapFill {
		return 0, 0, 0, false, fmt.Errorf("unsupported bitmap section operation, center %d sides %d", c, s)
	}
	return BitmapMode(c), sideModes[s], clip, hidden, nil
}

type PanelSkin struct {
	Layers        []PanelLayer
	Top, MinWidth int
}

func vector(v value, name string, size int) ([]value, error) {
	if v.kind != call || v.name != name || len(v.args) != size {
		return nil, fmt.Errorf("expected %s with %d components, found %s", name, size, v.name)
	}
	return v.args, nil
}
func integer(v value) (int, error) {
	i, e := strconv.Atoi(v.name)
	if e != nil || v.kind != numberValue {
		return 0, fmt.Errorf("expected integral theme value, found %s", v.name)
	}
	return i, nil
}
func margin(v value) (r [4]int, e error) {
	a, e := vector(v, "GRectMargin", 4)
	if e != nil {
		return r, e
	}
	for i := range a {
		r[i], e = integer(a[i])
		if e != nil {
			return r, e
		}
		if r[i] < 0 {
			return r, fmt.Errorf("negative panel inset %d", r[i])
		}
	}
	return r, nil
}
func atoms(v value, constructor string) ([]string, error) {
	if v.kind != call || v.name != constructor {
		return nil, fmt.Errorf("expected %s, found %s", constructor, v.name)
	}
	r := make([]string, len(v.args))
	for i, a := range v.args {
		if a.kind != symbolValue {
			return nil, fmt.Errorf("non-symbolic %s argument", constructor)
		}
		r[i] = a.name
	}
	return r, nil
}

func (s Style) WithPanelColor(rgb [3]int32) Style {
	return s.withControlColor("GFC_Control_Panel_Color_Inner", [4]byte{byte(rgb[0]), byte(rgb[1]), byte(rgb[2]), 0})
}

func (s Style) BorderFrameMargin() ([4]int, error) {
	if s.registry == nil {
		return [4]int{}, errors.New("border has no mounted theme")
	}
	v, err := s.registry.resolve(s.Name, "GFC_Control_Border_Size_Margin")
	if err != nil {
		return [4]int{}, err
	}
	return margin(v)
}

func (s Style) BorderFrameLayers(tint *[4]byte) ([]PanelLayer, error) {
	if tint != nil {
		s = s.withControlColor("GFC_Control_Border_Color_Frame", *tint)
	}
	if s.registry == nil {
		return nil, fmt.Errorf("border has no mounted theme")
	}
	v, ok, err := s.registry.find(s.Name, "GFC_Control_Renderer_Control")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("border %s has no renderer", s.Name)
	}
	switch v.name {
	case "GFC_CtrlTheme_Bitmap_Control_Border_Renderer_ControlEmpty":
		return nil, nil
	case "GFC_CtrlTheme_Bitmap_Control_Border_Renderer_ControlStandard":
		return s.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Border_Skin_Full_Default")
	default:
		return nil, fmt.Errorf("unsupported border renderer %s", v.name)
	}
}

func (s Style) withControlColor(propertyName string, channels [4]byte) Style {
	if s.registry == nil {
		return s
	}
	color := value{kind: call, name: "GColor"}
	for _, channel := range channels {
		color.args = append(color.args, value{kind: numberValue, name: strconv.Itoa(int(channel))})
	}
	view := *s.registry
	view.control = &controlProperty{property{s.Name, propertyName}, color}
	s.registry = &view
	return s
}

func (s Style) Panel(state string) (PanelSkin, error) {
	r := s.registry
	if r == nil {
		return PanelSkin{}, errors.New("style has no active theme")
	}
	var result PanelSkin
	noInnerFill := false
	for _, key := range []string{"NoInnerFill", "NoBorder"} {
		v, e := r.resolve(s.Name, "GFC_Control_Panel_Flag_"+key)
		if e != nil {
			return result, e
		}
		if v.kind == numberValue && v.name == "0" {
			continue
		}
		flags, e := atoms(v, "GFlags")
		if key == "NoInnerFill" && e == nil && slices.Equal(flags, []string{"GPanelCtrl", "GFC_CF_PANEL_NOINNERFILL"}) {
			noInnerFill = true
			continue
		}
		if key == "NoBorder" && e == nil && slices.Equal(flags, []string{"GPanelCtrl", "GFC_CF_PANEL_NOBORDER"}) {
			if !noInnerFill {
				result.Layers, e = s.PanelInner(state)
			}
			return result, e
		}
		return result, fmt.Errorf("panel has %s=%s", key, v.name)
	}
	border, e := r.resolve(s.Name, "GFC_Control_Panel_StyleId_Border")
	if e != nil {
		return result, e
	}
	bv, e := atoms(border, "GPropertyId")
	if e != nil {
		return result, e
	}
	if !slices.Equal(bv, []string{"GFC_Control_EmptyBorder_Style"}) {
		return result, fmt.Errorf("panel uses another border %v", bv)
	}
	v, e := r.resolve(s.Name, "GFC_Control_Panel_Flag_Title_Pos")
	if e != nil {
		return result, e
	}
	a, e := atoms(v, "GFlags")
	if e != nil {
		return result, e
	}
	if len(a) != 2 || a[0] != "GPanelCtrl" {
		return result, errors.New("unknown panel title position")
	}
	suffix := "Center"
	switch a[1] {
	case "GFC_CF_PANEL_TITLE_POS_OUTSIDE":
		suffix = "Outside"
	case "GFC_CF_PANEL_TITLE_POS_INSIDE":
		suffix = "Inside"
	case "GFC_CF_PANEL_TITLE_POS_CENTER":
	default:
		return result, fmt.Errorf("panel title position %s", a[1])
	}
	get := func(key string) ([4]int, error) {
		v, e := r.resolve(bv[0], "GFC_Control_Border_Size_"+key)
		if e != nil {
			return [4]int{}, e
		}
		return margin(v)
	}
	inset, e := get("TitleInsetMargin_" + suffix)
	if e != nil {
		return result, e
	}
	frame, e := get("TitleBorderMargin_" + suffix)
	if e != nil {
		return result, e
	}
	for _, key := range []string{"Margin", "ExtraMargin"} {
		m, e := get(key)
		if e != nil {
			return result, e
		}
		if m != [4]int{} {
			return result, fmt.Errorf("panel border uses nonempty %s", key)
		}
	}
	result.MinWidth = inset[0] + inset[2] + frame[0] + frame[2]
	result.Top = frame[1] + frame[3] + inset[1]
	if suffix == "Outside" {
		result.Top += inset[3]
	}

	if noInnerFill {
		return result, nil
	}
	result.Layers, e = s.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Panel_Skin_Inner_" + state)
	if e != nil {
		return result, e
	}
	return result, nil
}

func (s Style) PassivePanel() (PanelSkin, error) {
	skin, err := s.Panel("Default")
	if err != nil {
		return PanelSkin{}, err
	}
	for _, state := range []string{"Disable", "Winoff", "WinoffDisable"} {
		other, err := s.Panel(state)
		if err != nil {
			return PanelSkin{}, err
		}
		if other.Top != skin.Top || other.MinWidth != skin.MinWidth || !slices.Equal(skin.Layers, other.Layers) {
			return PanelSkin{}, errors.New("panel requires native focus or enable state")
		}
	}
	return skin, nil
}

func validBitmapPath(name string) bool {
	for strings.HasPrefix(name, "../") {
		name = name[3:]
	}
	return name != "." && !strings.ContainsAny(name, "\\:\x00") && fs.ValidPath(name)
}

func (r *Registry) panelLayer(style string, v value) (PanelLayer, error) {
	p, err := r.bitmapPaint(style, v)
	if err == nil && p.Center != BitmapFill && p.Path == "" {
		return p, errors.New("panel layer has no bitmap")
	}
	return p, err
}

func (r *Registry) bitmapPaint(style string, v value) (PanelLayer, error) {

	p := PanelLayer{Namespace: r.namespace, Columns: 1, Rows: 1, Sides: BitmapScale, Overwrite: true, Modulate: [4]uint8{255, 255, 255, 255}}
	var color value
	combine := []string{"Source", "Source"}
	for name, raw := range v.fields {
		val, e := r.evaluate(style, raw)
		if e != nil {
			return p, e
		}
		switch name {
		case "Center", "Image":

			if name == "Center" {
				if _, ok := v.fields["Image"]; ok {
					return p, errors.New("independent center and full bitmap require separate source rectangles")
				}
			}
			if val.kind != call || val.name != "GBitmap" || len(val.args) == 0 || val.args[0].kind != literal || !validBitmapPath(val.args[0].name) {
				return p, fmt.Errorf("unsupported panel image %q", val.name)
			}
			p.Path = val.args[0].name
			if len(val.args) == 1 {
				continue
			}
			form := val.args[1].name
			data := make([]int, len(val.args)-2)
			for i, a := range val.args[2:] {
				data[i], e = integer(a)
				if e != nil {
					return p, e
				}
			}
			switch {
			case form == "HVGrid" && len(data) == 4:
				p.Columns, p.Rows, p.Column, p.Row = data[0], data[1], data[2], data[3]
			case form == "Horizontal" && len(data) == 2:
				p.Columns, p.Column = data[0], data[1]
			case form == "Vertical" && len(data) == 2:
				p.Rows, p.Row = data[0], data[1]
			default:
				return p, fmt.Errorf("unsupported bitmap layout %s", form)
			}
			if p.Columns < 1 || p.Rows < 1 || p.Column < 0 || p.Row < 0 || p.Column >= p.Columns || p.Row >= p.Rows {
				return p, errors.New("invalid theme bitmap cell")
			}
		case "Margin", "Indent":
			m, e := margin(val)
			if e != nil {
				return p, e
			}
			if name == "Margin" {
				p.Margin = m
			} else {
				p.Indent = m
			}
		case "FactorColor":
			color = val
		case "FactorCombine":
			combine, e = atoms(val, "GColorCombine")
			if e != nil {
				return p, e
			}
		case "DestCombine":
			a, e := atoms(val, "GColorCombine")
			if e != nil {
				return p, e
			}
			switch {
			case slices.Equal(a, []string{"Source", "Disable"}):
				p.Overwrite = true
			case slices.Equal(a, []string{"BlendSource", "Disable"}),
				slices.Equal(a, []string{"BlendSource", "Source"}):

				p.Overwrite = false
			case slices.Equal(a, []string{"Add", "Disable"}):
				p.Add, p.Overwrite = true, false
			default:
				return p, fmt.Errorf("unsupported layer combine %v", a)
			}
		case "CenterFlags":
			bits, err := atoms(val, "GFlags")
			if err != nil || len(bits) != 3 || bits[0] != "GCtrlBitmapSkinSection" ||
				!slices.Contains(bits[1:], "GFC_BITMAPSKIN_SECTION_HBILINEAR") ||
				!slices.Contains(bits[1:], "GFC_BITMAPSKIN_SECTION_VTILE") {
				return p, fmt.Errorf("unsupported CenterFlags section %v", bits)
			}
		case "LeftFlags", "RightFlags":
			bits, e := atoms(val, "GFlags")
			if e != nil || len(bits) != 2 || bits[0] != "GCtrlBitmapSkinSection" {
				return p, fmt.Errorf("unsupported %s section %v", name, bits)
			}
			empty := bits[1] == "GFC_BITMAPSKIN_SECTION_EMPTY"
			fixed := bits[1] == "GFC_BITMAPSKIN_SECTION_VFIXED_CENTER"
			if !empty && !fixed {
				return p, fmt.Errorf("unsupported %s section %v", name, bits)
			}
			if name == "LeftFlags" {
				p.EmptyLeft, p.VFixedCenterLeft = empty, fixed
			} else {
				p.EmptyRight, p.VFixedCenterRight = empty, fixed
			}
		case "LayerFlags":
			bits, e := atoms(val, "GFlags")
			if e != nil {
				return p, e
			}
			if len(bits) == 0 || bits[0] != "GCtrlBitmapSkin" {
				return p, errors.New("bitmap flags require GCtrlBitmapSkin")
			}
			p.Center, p.Sides, p.Clip, p.HiddenSides, e = bitmapSections(bits[1:])
			if e != nil {
				return p, e
			}
		default:
			return p, fmt.Errorf("unsupported authored panel layer property %s", name)
		}
	}

	if _, ok := v.fields["CenterFlags"]; ok {
		if p.Center == BitmapFill || p.Center == BitmapEmpty {
			return p, errors.New("center sampling requires a bitmap center")
		}
		p.Center = BitmapHBilinearVTile
	}
	if _, ok := v.fields["Center"]; ok && p.Margin != [4]int{} {
		return p, errors.New("independent center bitmap with section margins")
	}
	if p.Center == BitmapFill {
		if p.Path != "" || p.Add || p.Overwrite || !slices.Equal(combine, []string{"Modulate", "Modulate"}) {
			return p, errors.New("unsupported solid center composition")
		}
	}
	if len(combine) != 2 {
		return p, errors.New("factor combine needs RGB and alpha operations")
	}
	for i := range 4 {
		op := combine[0]
		if i == 3 {
			op = combine[1]
		}
		switch op {
		case "Source":
			continue
		case "AddSigned", "Modulate":
			if op == "AddSigned" {
				if i == 3 {
					return p, errors.New("unsupported signed alpha factor")
				}
				p.SignedRGB = true
			}
			if color.kind != call || color.name != "GColor" || (len(color.args) != 3 && len(color.args) != 4) {
				return p, fmt.Errorf("unsupported modulation color %s", color.name)
			}
			component := 0
			if i < len(color.args) {
				var e error
				component, e = integer(color.args[i])
				if e != nil {
					return p, e
				}
			}
			if component < 0 || component > 255 {
				return p, errors.New("GColor channel outside byte range")
			}
			p.Modulate[i] = uint8(component)
			p.factorMask |= 1 << i
		default:
			return p, fmt.Errorf("unsupported bitmap factor mode %s", op)
		}
	}
	return p, nil
}

func (s Style) BoxSpacing(horizontal bool) (int, error) {
	if s.registry == nil {
		return 0, errors.New("box owner has no active theme")
	}
	key := "GFC_Control_BoxLayout_Size_VSpacing"
	if horizontal {
		key = "GFC_Control_BoxLayout_Size_HSpacing"
	}
	raw, err := s.registry.resolve(s.Name, key)
	if err != nil {
		return 0, err
	}
	n, err := integer(raw)
	if err == nil && int(int32(n)) != n {
		return 0, fmt.Errorf("BoxLayout spacing outside i32 on %s", s.Name)
	}
	return n, err
}

func (s Style) FormMargin() ([4]int, error) {
	if s.registry == nil {
		return [4]int{}, errors.New("form has no active theme")
	}
	v, err := s.registry.resolve(s.Name, "GFC_Control_BoxLayout_Size_OuterMargin")
	if err != nil {
		return [4]int{}, err
	}
	return margin(v)
}
