package theme

import "fmt"

type TableGridInk struct {
	Color [4]uint8
	Copy  bool
}

func (s Style) TableGridInk(disabled bool) (TableGridInk, string, error) {
	return s.ResolveTableGrid(TableActivityUnknown, disabled)
}

func (s Style) ResolveTableGrid(activity TableActivity, disabled bool) (TableGridInk, string, error) {
	if activity > TableActive {
		return TableGridInk{}, "", fmt.Errorf("invalid table activity: %d", activity)
	}
	recipe := func(state string) (TableGridInk, string, error) {
		var ink TableGridInk
		base := "GFC_Control_Table_"
		color, err := s.Color(base + "Color_Grid_" + state)
		if err != nil {
			return ink, "", err
		}
		v, err := s.registry.resolve(s.Name, base+"Combine_Grid_"+state)
		if err != nil {
			return ink, "", err
		}
		parts, err := atoms(v, "GColorCombine")
		if err != nil {
			return ink, "", err
		}
		if len(parts) != 2 {
			return ink, "", fmt.Errorf("invalid table grid combine %v", parts)
		}
		ink.Color = color
		switch {
		case parts[0] == "Source" && parts[1] == "Disable":
			ink.Copy = true
		case parts[0] == "BlendSource" && parts[1] == "Disable":
		default:
			return ink, fmt.Sprintf("unsupported Table Grid combine %v", parts), nil
		}
		return ink, "", nil
	}
	if disabled {
		return recipe("Disable")
	}
	switch activity {
	case TableInactive:
		return recipe("Inactive")
	case TableActive:
		return recipe("Default")
	}
	ink, pending, err := recipe("Default")
	if err != nil || pending != "" {
		return ink, pending, err
	}
	other, pending, err := recipe("Inactive")
	if err == nil && pending == "" && other != ink {
		pending = fmt.Sprintf("unresolved Table Grid active/inactive state (%v/%v)", ink, other)
	}
	return ink, pending, err
}
