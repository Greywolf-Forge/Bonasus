package gfc

import (
	"errors"
	"slices"
)

func (o *Owner) sectionCall(id uint64, method string, args []any) error {
	d := o.readDialog(id)
	if d == nil {
		return nil
	}
	if method == "setNumColumns" {
		count := args[0].(int32)
		if d.NumColumns == count {
			return nil
		}
		d, err := o.edit(id)
		if err != nil {
			return err
		}
		d.NumColumns = count
		o.modelDirty = true
		return nil
	}
	if method == "addTabSection" {
		if d.NumColumns < 0 {
			return errors.New("negative Section column count")
		}
		d, err := o.edit(id)
		if err != nil {
			return err
		}
		root := len(d.Nodes)

		if d.Tool != nil {
			d.Tool.Sections = append(d.Tool.Sections, BrushSection{Node: root, Columns: d.NumColumns})
		}
		d.append(Node{Kind: "TabItem", Parent: -1, Text: args[0].(string), Section: true})
		d.append(Node{Kind: "HBox", Parent: root, Section: true, EmptyColumns: d.NumColumns})
		o.rebuildTabs()
		return nil
	}
	pageArg := len(args) - 1
	if method == "addSectionCheckbox" || method == "addSectionRadioButton" || method == "addSectionSlider" || method == "addSectionSpinner" {
		pageArg = 4
	} else if method == "addSectionDropdown" {
		pageArg = 5
	}
	page := args[pageArg].(int32)
	if page < 0 {
		return nil
	}
	row := -1
	for i, n := range d.Nodes {
		if n.Kind != "TabItem" {
			continue
		}
		if page == 0 {
			if !n.Section {
				return errors.New("named page has no Section columns")
			}
			row = i + 1
			break
		}
		page--
	}
	if row < 0 {
		return nil
	}
	column := -1
	var used int32
	for i := row + 1; i < len(d.Nodes); i++ {
		n := &d.Nodes[i]
		if n.Parent != row {
			continue
		}
		if used == d.NumColumns {
			break
		}
		used++
		if n.columnChildren < d.Column {
			column = i
			break
		}
	}
	if d.NumColumns < 0 || column < 0 && (used >= d.NumColumns || d.Column <= 0 || d.Nodes[row].EmptyColumns <= 0) {
		return errors.New("no available column in Section")
	}
	child := Node{Section: true}
	switch method {
	case "addSectionSeparator":
		child.Kind = "HSeparator"
		if err := o.applyNamedStyle(&child.NamedStyle, "GFC_Control_StandardSeparator_Style"); err != nil {
			return err
		}
	case "addSectionLabel":
		child.Kind, child.Text = "Label", args[0].(string)
		if err := o.applyNamedStyle(&child.NamedStyle, "GFC_Control_StandardLabel_Style"); err != nil {
			return err
		}
	case "addSectionSpinner":
		child.Kind, child.Description = "Spinner", args[0].(string)
		child.Action = Callback{args[1].(string), args[2].(string), args[3].(string)}
		if err := o.tabSpin(&child, args); err != nil {
			return err
		}
	case "addSectionSlider":
		child.Kind, child.Description = "HSlider", args[0].(string)
		child.Action = Callback{args[1].(string), args[2].(string), args[3].(string)}
		child.Minimum, child.Maximum, child.Value = args[5].(int32), args[6].(int32), args[7].(int32)
		if child.Minimum > child.Maximum {
			return errors.New("GFC slider has an inverted range")
		}
		if err := o.applyNamedStyle(&child.NamedStyle, "GFC_Control_StandardSlider_Style"); err != nil {
			return err
		}
	case "addSectionDropdown":
		child.Kind, child.Description = "DropDown", args[0].(string)
		child.Items = slices.Clone(args[1].([]string))
		child.Action = Callback{args[2].(string), args[3].(string), args[4].(string)}
		child.Value = args[6].(int32)

		if err := o.tabComboStyle(&child); err != nil {
			return err
		}
	case "addSectionButton", "addSectionCheckbox", "addSectionRadioButton", "addSectionEditCtrl":
		child.Kind, child.Text = "Button", args[0].(string)
		if method == "addSectionEditCtrl" {
			child.Kind = "Edit"
		}
		if method == "addSectionCheckbox" || method == "addSectionRadioButton" {
			child.Kind = "CheckBox"
			if method == "addSectionRadioButton" {
				child.Kind = "RadioButton"
			}
			if args[5].(bool) {
				child.Value = 1
			}
		}
		child.Action = Callback{args[1].(string), args[2].(string), args[3].(string)}
		if err := o.applyNamedStyle(&child.NamedStyle, "GFC_Control_Standard"+child.Kind+"_Style"); err != nil {
			return err
		}
	default:
		return errors.New("unsupported Section insertion")
	}
	if child.Kind != "Label" && child.Kind != "HSeparator" {
		if child.Action.Module == "" || child.Action.Function == "" {
			return errors.New("Section control requires a callback")
		}
		if d.Expanding {
			child.Layout = []string{"LAYOUT_SIZE_HEXPANDING", "LAYOUT_SIZE_VEXPANDING"}
		}
	}
	d, err := o.edit(id)
	if err != nil {
		return err
	}
	columnOrdinal := used - 1
	if column < 0 {
		columnOrdinal = used
		column = len(d.Nodes)
		d.append(Node{Section: true, Kind: "VBox", Parent: row})
		d.Nodes[row].EmptyColumns--
	}
	child.Parent = column
	d.Nodes[column].columnChildren++
	d.append(child)
	if child.Kind == "RadioButton" {
		choice := columnOrdinal*d.Column + d.Nodes[column].columnChildren - 1
		d.registerRadio(len(d.Nodes)-1, choice)
	}
	o.rebuildTabs()
	return nil
}

func (d *Dialog) sectionPage(title string) int {
	first := -1
	for i, n := range d.Nodes {
		if n.Kind != "TabItem" {
			continue
		}
		if n.Text == title {
			return i
		}
		if first < 0 {
			first = i
		}
	}
	return first
}

func (d *Dialog) sectionCaption(title, caption, kind string) int {
	page := d.sectionPage(title)
	if page < 0 {
		return -1
	}
	slot := -1
	for i := page + 1; i < len(d.Nodes); i++ {
		n := &d.Nodes[i]
		key := n.Text
		if kind == "DropDown" {
			key = n.Description
		}
		if !n.Section || n.Kind != kind || key != caption {
			continue
		}
		if d.rootOf(i) == page {
			slot = i

			if kind != "DropDown" {
				break
			}
		}
	}
	return slot
}

func (o *Owner) sectionValue(id uint64, method string, args []any) (uint64, error) {
	d := o.readDialog(id)
	if d == nil {
		return 0, nil
	}
	kind := "CheckBox"
	if method == "getRadioButtonState" || method == "setRadioButtonState" {
		kind = "RadioButton"
	}
	if method == "getDropDownSelection" || method == "setDropDownSelection" {
		kind = "DropDown"
	}
	slot := d.sectionCaption(args[0].(string), args[1].(string), kind)
	if slot < 0 {
		return 0, nil
	}
	n := &d.Nodes[slot]
	if method == "getRadioButtonState" {
		if d.Nodes[n.RadioGroup].RadioSelection != 0 {
			return 1, nil
		}
		return 0, nil
	}
	if method == "getCheckBoxState" || method == "getDropDownSelection" {
		return uint64(n.Value), nil
	}
	var value int32
	if kind == "DropDown" {
		value = args[2].(int32)
	} else if args[2].(bool) {
		value = 1
	}
	if kind == "RadioButton" {
		if d.Nodes[n.RadioGroup].RadioSelection == value {
			return 0, nil
		}
		d, e := o.edit(id)
		if e != nil {
			return 0, e
		}
		d.selectRadio(slot, value)
		o.paintRadio(id, d, slot, nil)
		return 0, nil
	}
	if n.Value == value {
		return 0, nil
	}
	d, err := o.edit(id)
	if err != nil {
		return 0, err
	}
	d.Nodes[slot].Value = value
	o.recordPaint(PaintTarget{Owner: id, Index: slot}, nil)
	return 0, nil
}

func (o *Owner) sectionEditText(id uint64, args []any) error {
	d := o.readDialog(id)
	if d == nil {
		return nil
	}
	slot := d.sectionCaption(args[0].(string), args[1].(string), "Edit")
	if slot < 0 {
		return nil
	}
	replacement := args[2].(string)
	n := &d.Nodes[slot]
	if replacement != "" {
		data, chars, multiline, err := n.NamedStyle.EditLimits()
		if err != nil {
			return err
		}
		length := EditUnits(replacement)
		if data > 0 && EditUnits(n.Text)+length > data {
			return nil
		}
		if multiline {

			followsCR := false
			for _, r := range replacement {
				if followsCR {
					length--
				}
				followsCR = !followsCR && r == '\r'
			}
		}
		if chars > 0 && length > chars {
			return nil
		}
	}
	d, err := o.edit(id)
	if err != nil {
		return err
	}
	edit := &d.Nodes[slot]
	edit.Text = replacement
	edit.inputGeneration++
	edit.EditReplacement = edit.inputGeneration
	o.recordPaint(PaintTarget{Owner: id, Index: slot}, nil)
	return nil
}
