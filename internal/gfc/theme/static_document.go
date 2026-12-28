// SPDX-License-Identifier: MIT
package theme

import "fmt"

func (s Style) PlainStaticEditMetrics() (StaticEditMetrics, error) {
	if s.registry == nil {
		return StaticEditMetrics{}, fmt.Errorf("plain StaticEdit needs a mounted style")
	}
	for _, v := range []struct{ key, flag string }{
		{"NoInnerFill", "GFC_CF_EDIT_NOINNERFILL"},
		{"NoBorder", "GFC_CF_EDIT_NOBORDER"},
		{"History", "GFC_CF_EDIT_HISTORY_OFF"},
		{"Select", "GFC_CF_EDIT_SELECT_HIDDEN"},
		{"Multiline", "GFC_CF_EDIT_MULTILINE"},
		{"Wrap", "GFC_CF_EDIT_WRAP_WORD"},
		{"VAlign", "GFC_CF_EDIT_TOP"},
		{"HAlign", "GFC_CF_EDIT_LEFT"},
		{"ScrollFrame", "GFC_CF_EDIT_SCROLLFRAME"},
	} {
		raw, err := s.registry.resolve(s.Name, "GFC_Control_Edit_Flag_"+v.key)
		if err != nil {
			return StaticEditMetrics{}, err
		}
		names, err := atoms(raw, "GFlags")
		if err != nil {
			return StaticEditMetrics{}, fmt.Errorf("plain StaticEdit %s: %w", v.key, err)
		}
		seen := false
		for _, name := range names {
			if name == "GEditCtrl" {
				continue
			}
			if name != v.flag || seen {
				return StaticEditMetrics{}, fmt.Errorf("plain StaticEdit %s mode is not bound", v.key)
			}
			seen = true
		}
		if !seen {
			return StaticEditMetrics{}, fmt.Errorf("plain StaticEdit %s has no qualified mode", v.key)
		}
	}
	return s.StaticEditMetrics()
}
