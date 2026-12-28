package gfc

import (
	"bonasusx5/internal/gfc/theme"
	"fmt"
	"maps"
	"math"
	"slices"
)

type PopupChoiceRow struct {
	Text, Help string
	Data       int32
	Checked    bool `json:",omitempty"`
}
type PopupChoiceGroup struct {
	Style                   theme.Style `json:"-"`
	Count, Widget, Selected int32
	Rows                    map[int32]PopupChoiceRow
}
type PopupChoiceAnswer struct {
	Selected int32
	Checked  []bool
}

func (p PopupElement) SameChoice(other PopupElement) bool {
	a, b := p.Choice, other.Choice
	return a != nil && b != nil && p.Kind == other.Kind && p.Group == other.Group && p.Align == other.Align && a.Count == b.Count && a.Widget == b.Widget && a.Selected == b.Selected && p.Help == other.Help && maps.Equal(a.Rows, b.Rows)
}

func (a PopupChoiceAnswer) CheckboxBits() int32 {
	var bits uint32
	for i, pressed := range a.Checked {
		if pressed {
			bits |= 1 << (i % 32)
		}
	}
	return int32(bits)
}

func (f PopupForm) ChoiceAnswers(input map[int]PopupChoiceAnswer) (map[int]PopupChoiceAnswer, error) {
	var out map[int]PopupChoiceAnswer
	for slot, p := range f.Content {
		if p.Choice == nil {
			continue
		}
		c := p.Choice
		if c.Count < 0 || p.Group < 0 || p.Group == math.MaxInt32 {
			return nil, fmt.Errorf("invalid %s group %d", p.Kind, p.Group)
		}
		a, provided := input[slot]
		switch p.Kind {
		case "CheckBoxes":
			if provided && (len(a.Checked) != int(c.Count) || a.Selected != 0) {
				return nil, fmt.Errorf("invalid checkbox rows for group %d", p.Group)
			}

			if provided {
				a.Checked = slices.Clone(a.Checked)
			} else {
				a = p.InitialChoice()
			}
		case "ListBox":
			if len(c.Rows) != int(c.Count) || c.Selected < -1 || c.Selected >= c.Count {
				return nil, fmt.Errorf("invalid authored popup ListBox group %d", p.Group)
			}
			if !provided {
				a.Selected = c.Selected
			}
			if a.Checked != nil || a.Selected < -1 || a.Selected >= c.Count {
				return nil, fmt.Errorf("invalid popup ListBox selection for group %d", p.Group)
			}
			if _, ok := c.Rows[a.Selected]; a.Selected != -1 && !ok {
				return nil, fmt.Errorf("unknown popup ListBox row %d", a.Selected)
			}
		case "RadioButtons":
			if !provided && c.Count == 0 {
				a.Selected = -1
			}
			if a.Checked != nil || a.Selected < -1 || a.Selected >= c.Count {
				return nil, fmt.Errorf("invalid radio selection for group %d", p.Group)
			}
		default:
			return nil, fmt.Errorf("unknown popup choice family %s", p.Kind)
		}
		if out == nil {
			out = make(map[int]PopupChoiceAnswer)
		}
		out[slot] = a
	}
	for slot := range input {
		if _, ok := out[slot]; !ok {
			return nil, fmt.Errorf("unknown popup choice slot %d", slot)
		}
	}
	return out, nil
}

func (p PopupElement) InitialChoice() PopupChoiceAnswer {
	if p.Kind != "CheckBoxes" {
		return PopupChoiceAnswer{Selected: p.Choice.Selected}
	}
	a := PopupChoiceAnswer{Checked: make([]bool, p.Choice.Count)}
	for i := range a.Checked {
		a.Checked[i] = p.Choice.Rows[int32(i)].Checked
	}
	return a
}

func (f *PopupForm) AddCheckBoxes(group, count, widget, layout int32) error {
	if count < 0 || group < 0 || group == math.MaxInt32 || layout < 0 || layout > 3 {
		return fmt.Errorf("invalid checkbox group %d, count %d, layout %d", group, count, layout)
	}
	f.Content = append(f.Content, PopupElement{Kind: "CheckBoxes", Group: group, Align: layout, Choice: &PopupChoiceGroup{
		Count: count, Widget: widget, Rows: make(map[int32]PopupChoiceRow),
	}})
	return nil
}

func (f *PopupForm) updateCheckBox(group, index int32, change func(*PopupChoiceRow)) error {
	for i := len(f.Content) - 1; i >= 0; i-- {
		p := f.Content[i]
		if p.Kind != "CheckBoxes" || p.Group != group {
			continue
		}
		c := p.Choice
		if c == nil || index < 0 || index >= c.Count {
			return fmt.Errorf("invalid checkbox row %d in group %d", index, group)
		}
		row := c.Rows[index]
		change(&row)
		if c.Rows == nil {
			c.Rows = make(map[int32]PopupChoiceRow)
		}
		c.Rows[index] = row
		return nil
	}
	return fmt.Errorf("missing checkbox group %d", group)
}
func (f *PopupForm) SetCheckBoxText(group, index int32, text, help string) error {
	return f.updateCheckBox(group, index, func(row *PopupChoiceRow) { row.Text, row.Help = text, help })
}
func (f *PopupForm) SetCheckBoxState(group, index int32, checked bool) error {
	return f.updateCheckBox(group, index, func(row *PopupChoiceRow) { row.Checked = checked })
}

type PopupChoiceValue struct {
	Kind         string
	Group, Value int32
}

func (f PopupForm) ChoiceReturns(input map[int]PopupChoiceAnswer) ([]PopupChoiceValue, error) {
	answers, err := f.ChoiceAnswers(input)
	if err != nil || len(answers) == 0 {
		return nil, err
	}
	type key struct {
		kind  string
		group int32
	}
	collected := make(map[key]bool)
	var out []PopupChoiceValue
	for slot := len(f.Content) - 1; slot >= 0; slot-- {
		part := f.Content[slot]
		value, ok := answers[slot]
		k := key{part.Kind, part.Group}
		if !ok || collected[k] {
			continue
		}
		collected[k] = true
		result := PopupChoiceValue{Kind: part.Kind, Group: part.Group, Value: value.Selected}
		switch part.Kind {
		case "ListBox":

			result.Value = part.Choice.Rows[value.Selected].Data
		case "CheckBoxes":
			result.Value = value.CheckboxBits()
		}
		out = append(out, result)
	}
	return out, nil
}
