// SPDX-License-Identifier: MIT
package gfc

import (
	"bonasusx5/internal/gfc/theme"
	"errors"
	"fmt"
	"math"
)

type ChooserFieldFont struct{ Height, XAdvance, MaxWidth int32 }

type ChooserFieldMetrics struct {
	Label, Edit, Button, Combo ChooserFieldFont
	EditBox                    theme.EditGeometry

	PathCaptionWidth, WidestFilterWidth int32
}

type ChooserFields struct {
	Rows                                                                    ChooserRows
	PathLabel, PathEdit, NameLabel, NameEdit, OK, TypeLabel, Filter, Cancel Rect
}

func (t FileChooserText) FieldCaptions() (path, name, kind string) {
	return t.Folder + ":", t.Name + ":", t.Type + ":"
}

func PlaceChooserFields(client Rect, captions FileChooserText, m ChooserFieldMetrics) (ChooserFields, error) {
	if !validChooserRect(client) || m.PathCaptionWidth < 0 || m.WidestFilterWidth < 0 ||
		m.Label.Height <= 0 || m.Label.XAdvance <= 0 || m.Edit.Height <= 0 || m.Edit.XAdvance <= 0 || m.Edit.MaxWidth <= 0 ||
		m.Button.Height <= 0 || m.Button.XAdvance <= 0 || m.Combo.Height <= 0 {
		return ChooserFields{}, errors.New("invalid chooser control measurements")
	}
	const gap = 8
	_, name, kind := captions.FieldCaptions()

	countWidth := func(a, b string, font ChooserFieldFont) (int64, error) {
		n := max(1, EditUnits(a), EditUnits(b))
		if n > math.MaxInt32/int(font.XAdvance) {
			return 0, errors.New("chooser caption width exceeds GFC range")
		}
		return int64(n) * int64(font.XAdvance), nil
	}
	labelWidth, err := countWidth(name, kind, m.Label)
	if err != nil {
		return ChooserFields{}, err
	}
	buttonContent, err := countWidth(captions.Confirm, captions.Cancel, m.Button)
	if err != nil {
		return ChooserFields{}, err
	}
	buttonWidth := max(64, buttonContent+20)
	insets := m.EditBox.Insets()
	editMin := int64(m.Edit.MaxWidth) + int64(insets[0]) + int64(insets[2])
	editWidth, editHeight := m.EditBox.Preferred(int64(m.Edit.XAdvance)*15, int64(m.Edit.Height))
	comboWidth := int64(m.WidestFilterWidth) + 20 + 25
	buttonHeight := max(int64(m.Button.Height)+9, 31)
	comboHeight := max(int64(m.Combo.Height)+4, 31)
	pathHeight := max(int64(m.Label.Height), editHeight)
	nameHeight := max(pathHeight, buttonHeight)
	typeHeight := max(int64(m.Label.Height), buttonHeight, comboHeight)

	minWidth := max(int64(m.PathCaptionWidth)+gap+editMin, labelWidth+2*gap+max(editMin, 25)+buttonWidth) + 2*gap
	if max(minWidth, editMin, editWidth, comboWidth, pathHeight, nameHeight, typeHeight) > math.MaxInt32 {
		return ChooserFields{}, errors.New("chooser control query exceeds the GFC size range")
	}
	client.Width = max(client.Width, int32(minWidth))
	rows, err := PlaceChooserRows(client, int32(pathHeight), int32(nameHeight), int32(typeHeight))
	if err != nil {
		return ChooserFields{}, err
	}
	fixed := func(width int32) BoxMeasure {
		return BoxMeasure{Minimum: width, Preferred: width, Maximum: math.MaxInt32}
	}
	edit := BoxMeasure{Minimum: int32(editMin), Preferred: int32(editWidth), Maximum: math.MaxInt32, Expand: true}
	combo := BoxMeasure{Minimum: 25, Preferred: int32(comboWidth), Maximum: math.MaxInt32, Expand: true}
	place := func(row Rect, children ...BoxMeasure) ([]Rect, error) {
		const gap = 8
		sizes, err := AllocateBoxAxis(children, row.Width-int32(len(children)-1)*gap)
		if err != nil {
			return nil, err
		}
		out := make([]Rect, len(children))
		x := int64(row.X)
		for i, w := range sizes {
			if x+int64(w)-1 > math.MaxInt32 {
				return nil, fmt.Errorf("chooser child %d exceeds GFC coordinates", i)
			}
			out[i] = Rect{int32(x), row.Y, w, row.Height}
			x += int64(w) + gap
		}
		return out, nil
	}
	path, err := place(rows.Path, fixed(m.PathCaptionWidth), edit)
	if err != nil {
		return ChooserFields{}, err
	}
	label, button := fixed(int32(labelWidth)), fixed(int32(buttonWidth))
	named, err := place(rows.Name, label, edit, button)
	if err != nil {
		return ChooserFields{}, err
	}
	typed, err := place(rows.Type, label, combo, button)
	if err != nil {
		return ChooserFields{}, err
	}
	return ChooserFields{Rows: rows, PathLabel: path[0], PathEdit: path[1], NameLabel: named[0], NameEdit: named[1], OK: named[2], TypeLabel: typed[0], Filter: typed[1], Cancel: typed[2]}, nil
}
