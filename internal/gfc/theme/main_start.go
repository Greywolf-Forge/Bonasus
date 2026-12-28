package theme

import (
	"fmt"
	"math"
)

type MainStartTheme struct {
	Panel, Footer, Button Style
	Font                  FontFace
	Border                [4]int32
	Default, TextOffset   [2]int32
	HSpacing, VSpacing    int32
	Namespace             string
}

func (r *Registry) MainStart() (m MainStartTheme, err error) {
	for name, target := range map[string]*Style{"Panel_MainStart_Style": &m.Panel, "Panel_BottomBar_Style": &m.Footer, "Button_MainMenuSelection_Style": &m.Button} {
		s, e := r.Lookup(name)
		if e != nil {
			return m, e
		}
		if s == nil {
			return m, fmt.Errorf("missing MainStart style %s", name)
		}
		*target = *s
	}
	m.Namespace = r.namespace
	m.Font, err = r.fontFace("", "SF_CtrlTheme_Civ4_Control_Font_Size4_Normal")
	if err != nil {
		return m, err
	}
	m.Border, err = m.Button.ButtonBorder()
	if err != nil {
		return m, err
	}
	v, err := r.resolve(m.Button.Name, "GFC_Control_Button_Size_TextOffset")
	if err != nil {
		return m, err
	}
	values, err := vector(v, "GPoint", 2)
	if err != nil {
		return m, err
	}
	for i, v := range values {
		n, e := integer(v)
		if e != nil || n < math.MinInt32 || n > math.MaxInt32 {
			return m, fmt.Errorf("invalid MainStart caption offset")
		}
		m.TextOffset[i] = int32(n)
	}
	m.Default, err = m.Button.buttonDefault()
	if err != nil {
		return m, err
	}
	for key, out := range map[string]*int32{"GFC_Control_Layout_Size_HSpacing": &m.HSpacing, "GFC_Control_Layout_Size_VSpacing": &m.VSpacing} {
		v, e := r.resolve("GFC_Control_DefaultControl_Style", key)
		if e != nil {
			return m, e
		}
		n, e := integer(v)
		if e != nil || n < 0 || n > math.MaxInt32 {
			return m, fmt.Errorf("invalid %s", key)
		}
		*out = int32(n)
	}
	return m, nil
}

func (m MainStartTheme) MapSelectorPanel() (*Style, error) {
	return m.Panel.registry.Lookup("Panel_Main_Style")
}

func (m MainStartTheme) StagingRowPanel() (*Style, error) {
	return m.Panel.registry.Lookup("Panel_StagingRoom_Style")
}

func (m MainStartTheme) ButtonStyle(name string) (*Style, error) {
	return m.Panel.registry.Lookup(name)
}

type MenuHeading struct {
	Label   Style
	Caption PanelTitleCaption
}

type MenuPanelHeading struct {
	MenuHeading
	Margin, RowMargin [4]int
}
type MenuTitleStyle struct {
	MenuPanelHeading
	Columns  [2]Style
	Details  Style
	NameFace FontFace
}

func (m MainStartTheme) StandardLabel() (t MenuHeading, err error) {
	label, err := m.Panel.registry.Lookup("GFC_Control_StandardLabel_Style")
	if err != nil {
		return t, err
	}
	if label == nil {
		return t, fmt.Errorf("missing standard menu label style")
	}
	t.Label = *label
	t.Caption, err = label.TitleCaption("Default")
	return t, err
}

func (m MainStartTheme) Heading() (t MenuHeading, err error) {
	t, err = m.StandardLabel()
	if err == nil {
		t.Caption.Face, err = m.Panel.registry.fontFace("", "SF_CtrlTheme_Civ4_Control_Font_Size4_Bold")
	}
	return t, err
}

func (m MainStartTheme) PanelHeading() (t MenuPanelHeading, err error) {
	t.MenuHeading, err = m.Heading()
	if err == nil {
		err = m.menuMargins(&t.Margin, &t.RowMargin)
	}
	return t, err
}

func (m MainStartTheme) SelectorTitle() (t MenuTitleStyle, err error) {
	r := m.Panel.registry
	t.MenuPanelHeading, err = m.PanelHeading()
	if err != nil {
		return t, err
	}
	t.Columns, err = m.PanelColumns("Panel_Black50_Style")
	if err != nil {
		return t, err
	}
	details, err := r.Lookup("Panel_Tan15_Style")
	if err != nil {
		return t, err
	}
	if details == nil {
		return t, fmt.Errorf("missing selector panel Panel_Tan15_Style")
	}
	t.Details = *details
	t.NameFace, err = r.fontFace("", "SF_CtrlTheme_Civ4_Control_Font_Size3_Bold")
	if err != nil {
		return t, err
	}
	return t, err
}

func (m MainStartTheme) PanelColumns(right string) (out [2]Style, err error) {
	for i, name := range [2]string{"Panel_Black25_Style", right} {
		panel, err := m.Panel.registry.Lookup(name)
		if err != nil {
			return out, err
		}
		if panel == nil {
			return out, fmt.Errorf("missing selector panel %s", name)
		}
		out[i] = *panel
	}
	return out, nil
}

func (m MainStartTheme) menuMargins(outer, rowMargin *[4]int) error {
	r := m.Panel.registry
	override, err := r.resolve("", "SF_CtrlTheme_Civ4_Control_Layout_MainMenu_OuterMargin")
	if err != nil {
		return err
	}
	*outer, err = margin(override)
	if err != nil {
		return err
	}
	row, err := r.resolve("GFC_Control_DefaultControl_Style", "GFC_Control_BoxLayout_Size_OuterMargin")
	if err == nil {
		*rowMargin, err = margin(row)
	}
	return err
}

type WorldMenuStyle struct {
	MenuHeading
	Margin, RowMargin                    [4]int
	RightColumn, Details                 Style
	ClimateSea, World, Radio, RadioPanel Style
	Slider                               Style
	MapName, SectionTitle                MenuHeading
}

func (m MainStartTheme) WorldMenu() (out WorldMenuStyle, err error) {
	out.MenuHeading, err = m.Heading()
	if err == nil {
		err = m.menuMargins(&out.Margin, &out.RowMargin)
	}
	if err != nil {
		return out, err
	}
	for _, entry := range []struct {
		name string
		dst  *Style
	}{
		{"Panel_Black50_Style", &out.RightColumn},
		{"Panel_Tan15_Style", &out.Details},
		{"Panel_Black25A_Style", &out.ClimateSea},
		{"Panel_Black25B_Style", &out.World},
		{"Button_ToggleRadio_Style", &out.Radio},
		{"Panel_TanT_Style", &out.RadioPanel},
		{"GFC_Control_StandardSlider_Style", &out.Slider},
	} {
		st, e := m.Panel.registry.Lookup(entry.name)
		if e != nil {
			return out, e
		}
		if st == nil {
			return out, fmt.Errorf("world menu requires %s", entry.name)
		}
		*entry.dst = *st
	}
	out.MapName, err = m.StandardLabel()
	if err == nil {
		out.MapName.Caption.Face, err = m.Panel.registry.fontFace("", "SF_CtrlTheme_Civ4_Control_Font_Size3_Bold")
	}
	if err == nil {
		out.SectionTitle, err = m.SectionHeading()
	}
	return out, err
}

func (m MainStartTheme) LeaderHeading() (MenuHeading, error) {
	h, err := m.StandardLabel()
	if err == nil {
		h.Caption.Face, err = h.Label.NumericFont(3, "b")
	}
	if err == nil {
		h.Caption.Foreground, err = h.Label.Color("SF_CtrlTheme_Civ4_Control_Color_Leader")
	}
	return h, err
}

func (m MainStartTheme) SectionHeading() (MenuHeading, error) {
	out, err := m.StandardLabel()
	if err == nil {
		out.Caption.Face, err = m.Panel.registry.fontFace("", "SF_CtrlTheme_Civ4_Control_Font_Size3_Normal")
	}
	if err == nil {
		out.Caption.Foreground, err = out.Label.Color("SF_CtrlTheme_Civ4_Control_Color_HeaderText")
	}
	return out, err
}

func (m MainStartTheme) CheckBox() (Style, error) {
	st, err := m.Panel.registry.Lookup("GFC_Control_StandardCheckBox_Style")
	if err != nil {
		return Style{}, err
	}
	if st == nil {
		return Style{}, fmt.Errorf("missing standard checkbox style")
	}
	return *st, nil
}

func (m MainStartTheme) SetupPanels() (outer, body, scroll Style, err error) {
	for _, entry := range []struct {
		name string
		out  *Style
	}{{"Panel_TanT_Style", &outer}, {"Panel_Black25_Style", &body}, {"GFC_Control_StandardScrollPanel_Style", &scroll}} {
		st, e := m.Panel.registry.Lookup(entry.name)
		if e != nil {
			return outer, body, scroll, e
		}
		if st == nil {
			return outer, body, scroll, fmt.Errorf("missing Custom Game panel %s", entry.name)
		}
		*entry.out = *st
	}
	return outer, body, scroll, nil
}

func (m MainStartTheme) MapDescription() (Style, FontFace, error) {
	r := m.Panel.registry
	st, err := r.Lookup("SF_CtrlTheme_Civ4_Control_Edit_StaticEdit_Style")
	if err != nil {
		return Style{}, FontFace{}, err
	}
	if st == nil {
		return Style{}, FontFace{}, fmt.Errorf("missing selector StaticEdit style")
	}
	face, err := r.fontFace("", "SF_CtrlTheme_Civ4_Control_Font_Size3_Normal")
	return *st, face, err
}
