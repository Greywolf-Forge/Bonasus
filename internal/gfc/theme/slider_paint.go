package theme

import (
	"fmt"
	"slices"
)

var sliderPaintStates = []string{"Default", "Press", "Rollover", "Disable", "Focus", "FocusPress", "FocusRollover", "FocusDisable", "Winoff", "WinoffDisable", "WinoffRollover"}
var sliderBorderStates = []string{"Default", "Disable", "Focus", "FocusDisable", "Winoff", "WinoffDisable"}

type SliderPaint struct {
	Style, GripStyle Style
	Metrics          SliderMetrics
	FillStyle        string
	materials        map[string]map[string][]PanelLayer
	grip             ButtonBackgrounds
}

func (p SliderPaint) States(part string) []string {
	if part == "Border" {
		return slices.Clone(sliderBorderStates)
	}
	return slices.Clone(sliderPaintStates)
}
func (p *SliderPaint) GripLayers(state string, rollover bool) ([]PanelLayer, error) {
	return p.grip.Resolve(state, rollover)
}
func (p SliderPaint) Layers(part, state string) []PanelLayer {
	m := p.materials[part]
	if layers, ok := m[state]; ok {
		return layers
	}
	return m["Default"]
}

func (s Style) sliderFlags(key string) ([]string, error) {
	v, err := s.registry.resolve(s.Name, "GFC_Control_Slider_Flag_"+key)
	if err != nil {
		return nil, err
	}
	if v.kind == numberValue && v.name == "0" {
		return nil, nil
	}
	a, err := atoms(v, "GFlags")
	if err != nil || len(a) < 1 || a[0] != "GSliderCtrl" {
		return nil, fmt.Errorf("invalid slider %s flags", key)
	}
	return a[1:], nil
}

func (s Style) SliderPaint(vertical bool) (p SliderPaint, err error) {
	p.Style = s
	if s.registry == nil {
		return p, fmt.Errorf("slider %s has no active theme", s.Name)
	}
	for key, want := range map[string]string{
		"GFC_Control_Renderer_Control":   "GFC_CtrlTheme_Bitmap_Control_Slider_Renderer_Control",
		"GFC_Control_Update_ChildLayout": "GFC_CtrlTheme_Bitmap_Control_Slider_Update_ChildLayout",
	} {
		got, ok, e := s.registry.find(s.Name, key)
		if e != nil {
			return p, e
		}
		if !ok || got.name != want {
			return p, fmt.Errorf("unsupported slider %s", key)
		}
	}
	axis, horizontal, verticalAlign := "H", "LEFT", "VCENTER"
	if vertical {
		axis, horizontal, verticalAlign = "V", "HCENTER", "TOP"
	}
	for key, want := range map[string]string{
		"NoInnerFill":         "GFC_CF_SLIDER_NOINNERFILL",
		axis + "Track_HAlign": "GFC_CF_SLIDER_" + horizontal,
		axis + "Track_VAlign": "GFC_CF_SLIDER_" + verticalAlign,
		axis + "Grip_Align":   "GFC_CF_SLIDER_GRIP_CENTER",
	} {
		a, e := s.sliderFlags(key)
		if e != nil {
			return p, e
		}
		if !slices.Equal(a, []string{want}) {
			return p, fmt.Errorf("unsupported slider %s", key)
		}
	}
	for _, key := range []string{"Discontinuous", "TrackStepping", "SnapTo_OnDrop", "SnapTo_OnDrag"} {
		a, e := s.sliderFlags(key)
		if e != nil {
			return p, e
		}
		if len(a) != 0 {
			return p, fmt.Errorf("unsupported slider %s", key)
		}
	}
	a, err := s.sliderFlags(axis + "Track_FillStyle")
	if err != nil {
		return p, err
	}
	if len(a) != 0 {
		if len(a) != 1 || !slices.Contains([]string{"GFC_CF_SLIDER_FILL_UP", "GFC_CF_SLIDER_FILL_DOWN", "GFC_CF_SLIDER_FILL_ALL"}, a[0]) {
			return p, fmt.Errorf("unsupported slider track fill style")
		}
		p.FillStyle = a[0]
	}
	p.Metrics, p.GripStyle, err = s.SliderMetrics(vertical)
	if err != nil {
		return p, err
	}
	child, ok, e := s.registry.find(s.Name, "GFC_Control_Slider_Child_"+axis+"Grip")
	if e != nil {
		return p, e
	}
	if !ok || child.name != "GFC_CtrlTheme_Bitmap_Control_Slider_Child_"+axis+"GripButton" {
		return p, fmt.Errorf("unsupported slider grip child")
	}
	standard, e := p.GripStyle.StandardButtonPaint()
	if e != nil {
		return p, e
	}
	if !standard {
		return p, fmt.Errorf("unsupported slider grip renderer")
	}
	p.grip, e = p.GripStyle.ButtonBackgrounds()
	if e != nil {
		return p, e
	}
	p.materials = make(map[string]map[string][]PanelLayer)
	for _, part := range []string{"Inner", "Fill", "FillColor", "Border"} {
		st := s
		prefix := "GFC_CtrlTheme_Bitmap_Control_Slider_Skin_" + axis + "Track_" + part + "_"
		states := sliderPaintStates
		if part == "Border" {
			states = sliderBorderStates
		}
		m := make(map[string][]PanelLayer)
		p.materials[part] = m
		for _, state := range states {
			key := prefix + state
			v, ok, e := st.registry.find(st.Name, key)
			if e != nil {
				return p, e
			}
			if ok {
				v, e = st.registry.resolve(st.Name, key)
				if e != nil {
					return p, e
				}
			}
			if !ok || v.kind == numberValue && v.name == "0" {
				if part == "Border" {
					m[state] = nil
					continue
				}

				if state == "Default" {
					return p, fmt.Errorf("slider null %s default skin is outside the bitmap profile", part)
				}
				m[state] = m["Default"]
				continue
			}
			m[state], e = st.BitmapLayers(key)
			if e != nil {
				return p, e
			}
		}
	}
	return p, nil
}
