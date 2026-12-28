package theme

import (
	"fmt"
	"slices"
)

func (s Style) TableInnerLayers(disabled bool) ([]PanelLayer, string, error) {
	return s.ResolveTableInner(TableActivityUnknown, disabled)
}

func (s Style) ResolveTableInner(activity TableActivity, disabled bool) ([]PanelLayer, string, error) {
	if activity > TableActive {
		return nil, "", fmt.Errorf("invalid table activity: %d", activity)
	}
	if s.registry == nil {
		return nil, "", fmt.Errorf("table has no active theme")
	}
	flag, err := s.registry.resolve(s.Name, "GFC_Control_Table_Flag_NoInnerFill")
	if err != nil {
		return nil, "", err
	}
	if !(flag.kind == numberValue && flag.name == "0") {
		bits, err := atoms(flag, "GFlags")
		if err != nil || !slices.Equal(bits, []string{"GTableCtrl", "GFC_CF_TABLE_NOINNERFILL"}) {
			return nil, "", fmt.Errorf("invalid Table NoInnerFill flag")
		}
		return nil, "", nil
	}
	resolve := func(states ...string) ([]PanelLayer, bool, error) {
		for _, state := range states {
			key := "GFC_CtrlTheme_Bitmap_Control_Table_Skin_Inner_" + state
			if _, present, err := s.registry.find(s.Name, key); err != nil {
				return nil, false, err
			} else if !present {
				continue
			}
			value, err := s.registry.resolve(s.Name, key)
			if err != nil {
				return nil, false, err
			}
			if value.kind == numberValue && value.name == "0" {
				continue
			}
			layers, err := s.BitmapLayers(key)
			return layers, true, err
		}
		return nil, false, nil
	}
	active, inactive := []string{"Default"}, []string{"Inactive", "Default"}
	if disabled {
		active = []string{"Disable", "Default"}
		inactive = []string{"InactiveDisable", "Disable", "Default"}
	}
	states := active
	if activity == TableInactive {
		states = inactive
	}
	layers, present, err := resolve(states...)
	if err != nil {
		return nil, "", err
	}
	if !present {
		return nil, "built-in Table Inner primitive", nil
	}
	if activity != TableActivityUnknown {
		return layers, "", nil
	}
	other, otherPresent, err := resolve(inactive...)
	if err != nil {
		return nil, "", err
	}
	if !otherPresent || !slices.Equal(layers, other) {
		return nil, "unresolved Table Inner active/inactive state", nil
	}
	return layers, "", nil
}
