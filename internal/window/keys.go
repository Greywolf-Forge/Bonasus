//go:build libgodot && linux && amd64 && cgo

package window

import "strconv"

func keyToken(k, location int) string {
	const special = 1 << 22
	if k >= 'A' && k <= 'Z' || k >= '0' && k <= '9' {
		return "KB_" + string(rune(k))
	}
	if k >= special+0x1c && k <= special+0x27 {
		return "KB_F" + strconv.Itoa(k-special-0x1c+1)
	}
	if k >= special+0x86 && k <= special+0x8f {
		return "KB_NUMPAD" + strconv.Itoa(k-special-0x86)
	}
	if k >= special+0x15 && k <= special+0x18 {
		if location != 1 && location != 2 {
			return ""
		}
		side := "L"
		if location == 2 {
			side = "R"
		}
		switch k - special {
		case 0x15:
			return "KB_" + side + "SHIFT"
		case 0x16:
			return "KB_" + side + "CONTROL"
		case 0x18:
			return "KB_" + side + "ALT"
		}
	}
	suffix := nativeKeyNames[k]
	if suffix == "" {
		return ""
	}
	return "KB_" + suffix
}

const nativeSpecial = 1 << 22

var nativeKeyNames = map[int]string{
	'-': "MINUS", '=': "EQUALS", '[': "LBRACKET", ']': "RBRACKET", ';': "SEMICOLON", '\'': "APOSTROPHE", '`': "GRAVE", '\\': "BACKSLASH", ',': "COMMA", '.': "PERIOD", '/': "SLASH", ' ': "SPACE", '@': "AT", '_': "UNDERLINE", ':': "COLON",
	nativeSpecial + 1: "ESCAPE", nativeSpecial + 2: "TAB", nativeSpecial + 3: "TAB", nativeSpecial + 4: "BACKSPACE", nativeSpecial + 5: "RETURN", nativeSpecial + 6: "NUMPADENTER", nativeSpecial + 7: "INSERT", nativeSpecial + 8: "DELETE", nativeSpecial + 9: "PAUSE", nativeSpecial + 10: "SYSRQ", nativeSpecial + 11: "SYSRQ", nativeSpecial + 13: "HOME", nativeSpecial + 14: "END", nativeSpecial + 15: "LEFT", nativeSpecial + 16: "UP", nativeSpecial + 17: "RIGHT", nativeSpecial + 18: "DOWN", nativeSpecial + 19: "PGUP", nativeSpecial + 20: "PGDN", nativeSpecial + 25: "CAPSLOCK", nativeSpecial + 26: "NUMLOCK", nativeSpecial + 27: "SCROLL", nativeSpecial + 0x81: "NUMPADSTAR", nativeSpecial + 0x82: "NUMPADSLASH", nativeSpecial + 0x83: "NUMPADMINUS", nativeSpecial + 0x84: "NUMPADPERIOD", nativeSpecial + 0x85: "NUMPADPLUS", nativeSpecial + 0x4c: "VOLUMEDOWN", nativeSpecial + 0x4e: "VOLUMEUP",
}
