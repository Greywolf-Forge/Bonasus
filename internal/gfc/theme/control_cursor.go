// SPDX-License-Identifier: MIT
package theme

import "fmt"

func (s Style) ControlCursorDefault() (string, error) {
	if s.registry == nil {
		return "", fmt.Errorf("control cursor requires the mounted theme")
	}
	for _, key := range []string{"GFC_Control_Cursor_Default", "GFC_Control_Cursor_Arrow"} {
		symbol, err := s.cursorSymbol(s.Name, key)
		if err != nil {
			return "", err
		}
		if symbol != "" {
			return symbol, nil
		}
	}
	return "", fmt.Errorf("control cursor has no Default or Arrow resource")
}

func (s Style) cursorSymbol(owner, key string) (string, error) {
	seen := make(map[property]bool)
	first := true
	for {
		p := property{owner, key}
		if seen[p] {
			return "", fmt.Errorf("cyclic cursor property %s[%s]", owner, key)
		}
		seen[p] = true
		v, found, err := s.registry.find(owner, key)
		if err != nil {
			return "", err
		}
		if !found {
			if first {
				return "", nil
			}
			return "", fmt.Errorf("unresolved cursor property %s[%s]", owner, key)
		}
		first = false
		switch v.kind {
		case numberValue:
			n, err := integer(v)
			if err != nil || n != 0 {
				return "", fmt.Errorf("cursor property %s[%s] is not a resource or null", owner, key)
			}
			return "", nil
		case symbolValue:
			switch v.name {
			case "GFC_Draw_Cursor_Custom", "GFC_Draw_Cursor_None",
				"GFC_Draw_Cursor_Arrow", "GFC_Draw_Cursor_ReverseArrow",
				"GFC_Draw_Cursor_Cross", "GFC_Draw_Cursor_No", "GFC_Draw_Cursor_Text",
				"GFC_Draw_Cursor_Wait", "GFC_Draw_Cursor_Help", "GFC_Draw_Cursor_Link",
				"GFC_Draw_Cursor_DragNone", "GFC_Draw_Cursor_DragCopy",
				"GFC_Draw_Cursor_DragMove", "GFC_Draw_Cursor_DragLink",
				"GFC_Draw_Cursor_Up", "GFC_Draw_Cursor_Down",
				"GFC_Draw_Cursor_Right", "GFC_Draw_Cursor_Left",
				"GFC_Draw_Cursor_VSplit", "GFC_Draw_Cursor_HSplit",
				"GFC_Draw_Cursor_Size_All", "GFC_Draw_Cursor_Size_Up",
				"GFC_Draw_Cursor_Size_Down", "GFC_Draw_Cursor_Size_Right",
				"GFC_Draw_Cursor_Size_Left", "GFC_Draw_Cursor_Size_UpDown",
				"GFC_Draw_Cursor_Size_LeftRight", "GFC_Draw_Cursor_Size_UpLeft",
				"GFC_Draw_Cursor_Size_UpRight", "GFC_Draw_Cursor_Size_DownLeft",
				"GFC_Draw_Cursor_Size_DownRight":
				return v.name, nil
			}
			key = v.name
		case selection:
			if len(v.args) != 1 || v.args[0].kind != symbolValue {
				return "", fmt.Errorf("invalid cursor property selection")
			}
			owner, key = v.name, v.args[0].name
		default:
			return "", fmt.Errorf("cursor property %s[%s] is not a resource", owner, key)
		}
	}
}
