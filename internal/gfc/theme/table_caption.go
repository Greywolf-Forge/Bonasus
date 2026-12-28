// SPDX-License-Identifier: MIT
package theme

import "fmt"

type TableTextRole uint8

const (
	TableTextDefault TableTextRole = iota
	TableTextOffselect
	TableTextMultiselect
	TableTextSelect
)

type TableCaptionInk struct {
	Text, Shadow                [4]uint8
	ShadowDraw, TextSourceAlpha bool
}

func (s Style) TableCaptionInk(role TableTextRole, activity TableActivity, disabled bool) (ink TableCaptionInk, pending string, err error) {
	if s.registry == nil || role > TableTextSelect || activity > TableActive {
		return ink, "", fmt.Errorf("invalid table caption role %d or activity %d", role, activity)
	}
	if activity == TableActivityUnknown && !disabled {
		on, p, err := s.TableCaptionInk(role, TableActive, false)
		if err != nil || p != "" {
			return ink, p, err
		}
		off, p, err := s.TableCaptionInk(role, TableInactive, false)
		if err != nil || p != "" {
			return ink, p, err
		}
		if on != off {
			return ink, "Table caption requires control activity", nil
		}
		return on, "", nil
	}
	state := [...]string{"", "Offselect", "Multiselect", "Select"}[role]
	if disabled {
		state = "Disable" + state
	} else if activity == TableInactive {
		state = "Inactive" + state
	}
	if state == "" {
		state = "Default"
	}
	for _, part := range []string{"Text", "TextShadow"} {
		suffix := part + "_" + state
		base := "GFC_Control_Table_Combine_" + suffix

		dest := []string{"Disable", "Disable"}
		if value, ok, e := s.registry.find(s.Name, base+"_Dest"); e != nil {
			return ink, "", e
		} else if ok {
			v, e := s.registry.evaluate(s.Name, value)
			if e != nil {
				return ink, "", e
			}
			if v.kind != numberValue || v.name != "0" {
				dest, e = atoms(v, "GColorCombine")
				if e != nil || len(dest) != 2 {
					return ink, "", fmt.Errorf("invalid Table %s destination %v", suffix, dest)
				}
			}
		}
		if part == "TextShadow" && dest[0] == "Disable" && dest[1] == "Disable" {
			continue
		}
		if dest[0] != "BlendSource" || dest[1] != "Disable" {
			return ink, fmt.Sprintf("Table %s destination %v", suffix, dest), nil
		}
		sourceAlpha := true
		if _, ok, e := s.registry.find(s.Name, base+"_Factor"); e != nil {
			return ink, "", e
		} else if ok {
			sourceAlpha, e = s.captionFactor("Table", part, state)
			if e != nil {
				return ink, "", e
			}
		}
		key := "GFC_Control_Table_Color_" + suffix
		var c [4]uint8
		if _, ok, e := s.registry.find(s.Name, key); e != nil {
			return ink, "", e
		} else if ok {
			c, e = s.Color(key)
			if e != nil {
				return ink, "", e
			}
		} else if role == TableTextDefault || role == TableTextOffselect {
			c = [4]uint8{255, 255, 255, 0}
		}
		if sourceAlpha {
			c[3] = 255
		}
		if part == "Text" {
			ink.Text, ink.TextSourceAlpha = c, sourceAlpha
		} else {
			ink.Shadow, ink.ShadowDraw = c, true
		}
	}
	return ink, "", nil
}
