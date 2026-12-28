package gfc

import (
	"fmt"
	"math"
	"slices"
)

func retainedTabValue(kind string) bool {
	return kind == "Spinner" || kind == "DropDown" || kind == "CheckBox" || kind == "RadioButton" || kind == "HSlider" || kind == "VSlider"
}

func tabValue(raw any) (int32, error) {
	var number float64
	switch v := raw.(type) {
	case bool:
		if v {
			return 1, nil
		}
		return 0, nil
	case int32:
		number = float64(v)
	case uint32:
		number = float64(v)
	case float64:
		number = v
	default:
		return 0, fmt.Errorf("invalid numeric tab value %T", raw)
	}
	number = math.Trunc(float64(float32(number)))
	if math.IsNaN(number) || number < math.MinInt32 || number > math.MaxInt32 {
		return 0, fmt.Errorf("tab value outside int32")
	}
	return int32(number), nil
}

func (d *Dialog) namedSlot(name string, headerFirst bool) int {
	if name == "" {
		return -1
	}
	if headerFirst {
		for i := len(d.Nodes) - 1; i >= 0; i-- {
			n := &d.Nodes[i]
			if n.Kind == "TabItem" && n.Name == name {
				return i
			}
		}
	}
	for i := len(d.Nodes) - 1; i >= 0; i-- {
		n := &d.Nodes[i]
		if n.Name == name && n.Kind != "VBox" && n.Kind != "HBox" && n.Kind != "Spacer" && n.Kind != "TabItem" {
			return i
		}
	}
	return -1
}

func (o *Owner) TabText(id uint64, args []any) (string, error) {
	if !o.active || len(args) != 1 {
		return "", fmt.Errorf("getText needs one control name in a GFC transaction")
	}
	name, ok := args[0].(string)
	if !ok {
		return "", fmt.Errorf("getText needs a control name")
	}
	d := o.readDialog(id)
	if d != nil {
		if i := d.namedSlot(name, true); i >= 0 {
			switch n := d.Nodes[i]; n.Kind {
			case "TabItem", "Panel", "TitledPanel", "Label", "Edit", "Button", "CheckBox", "RadioButton":
				return n.Text, nil
			}
		}
	}
	return "", nil
}

func (d *Dialog) namedNumber(name string, member bool) int64 {
	slot := d.namedSlot(name, false)
	if slot < 0 {
		return 0
	}
	n := &d.Nodes[slot]
	if n.Kind == "RadioButton" {
		if member {
			return int64(n.RadioChoice)
		}
		return int64(d.Nodes[n.RadioGroup].RadioSelection)
	}
	if !member {
		switch n.Kind {
		case "CheckBox":
			return int64(uint32(n.Value))
		case "DropDown", "HSlider", "VSlider":
			return int64(n.Value)
		}
	}
	return 0
}

func (d *Dialog) updateNamed(method, name string, value any) (int, error) {
	pos := d.namedSlot(name, method == "setText")
	if pos < 0 {
		return -1, nil
	}
	n := &d.Nodes[pos]
	switch method {
	case "setText":
		switch n.Kind {
		case "Edit":

			n.inputGeneration++
			n.Text = value.(string)
			return pos, nil
		case "TabItem", "Panel", "TitledPanel", "Label", "Button", "CheckBox", "RadioButton":
			n.Text = value.(string)
			return pos, nil
		}
	case "changeDropdownContents":
		if n.Kind != "DropDown" {
			return -1, fmt.Errorf("changeDropdownContents target %q is not a dropdown", name)
		}
		n.Items = slices.Clone(value.([]string))
		return pos, nil
	case "setValue":
		if n.Spin != nil {
			n.Spin.Set(value.(float32))
			return pos, nil
		}
		v := value.(int32)
		switch n.Kind {
		case "CheckBox":
			n.Value = v
		case "HSlider", "VSlider":
			n.Value = max(n.Minimum, min(v, n.Maximum))
		case "DropDown":
			if v < 0 || int(v) >= len(n.Items) {
				return -1, nil
			}
			n.Value = v
		case "RadioButton":
			if !d.setRadioChoice(pos, v) {
				return -1, nil
			}
		default:
			return -1, nil
		}
		return pos, nil
	}
	return -1, nil
}
