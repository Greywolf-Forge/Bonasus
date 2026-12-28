package theme

import (
	"fmt"
	"slices"
)

type TableActivity uint8

const (
	TableActivityUnknown TableActivity = iota
	TableInactive
	TableActive
)

type TableRowState struct {
	Activity                                             TableActivity
	Alternate, Selected, Multiselect, Disabled, Rollover bool
}

func (s Style) TableRowLayers(alternate, selected, disabled bool) ([]PanelLayer, string, error) {
	return s.ResolveTableRow(TableRowState{Alternate: alternate, Selected: selected, Disabled: disabled})
}
func (s Style) TableRowRolloverLayers(alternate, selected, disabled bool) ([]PanelLayer, string, error) {
	return s.ResolveTableRow(TableRowState{Alternate: alternate, Selected: selected, Disabled: disabled, Rollover: true})
}

func (s Style) ResolveTableRow(row TableRowState) ([]PanelLayer, string, error) {
	if row.Activity > TableActive || row.Selected && row.Multiselect {
		return nil, "", fmt.Errorf("invalid table row state: %+v", row)
	}
	alternate, selected, disabled, rollover := row.Alternate, row.Selected, row.Disabled, row.Rollover
	if s.registry == nil {
		return nil, "", fmt.Errorf("table has no active theme")
	}
	prefix := "GFC_CtrlTheme_Bitmap_Control_Table_Skin_Row_"
	if alternate {
		prefix += "Alt_"
	}
	role := func(index int) string {
		name := ""
		if index&4 != 0 {
			name += "Inactive"
		}
		if index&2 != 0 {
			name += "Disable"
		}
		if selected {
			name += "Select"
		} else if row.Multiselect {
			name += "Multiselect"
		}
		if index&1 != 0 {
			name += "Rollover"
		}
		if name == "" {
			name = "Default"
		}
		return name
	}
	resolve := func(inactive bool) ([]PanelLayer, bool, error) {
		index := 0
		if inactive {
			index += 4
		}
		if disabled {
			index += 2
		}
		if rollover {
			index++
		}

		states := []int{index}
		if rollover {
			states = append(states, index-1)
		}
		if inactive {
			states = append(states, index-4)
		}
		if disabled {
			states = append(states, index-2)
			if inactive {
				states = append(states, index-6)
			}
		}
		for _, state := range states {
			key := prefix + role(state)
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
	layers, present, err := resolve(row.Activity == TableInactive)
	if err != nil {
		return nil, "", err
	}
	if row.Activity == TableActivityUnknown {
		other, otherPresent, err := resolve(true)
		if err != nil {
			return nil, "", err
		}
		if present != otherPresent || !slices.Equal(layers, other) {
			return nil, "unresolved Table Row active/inactive state", nil
		}
	}
	if !present {
		return nil, "Table Row-to-Cell background fallback", nil
	}
	return layers, "", nil
}
