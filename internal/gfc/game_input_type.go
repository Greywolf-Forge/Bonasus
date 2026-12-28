package gfc

func GameInputTypeFromGFCSymbol(sourceSymbol uint32) int32 {
	switch {
	case sourceSymbol >= 0x30 && sourceSymbol <= 0x39:
		return int32(sourceSymbol - 0x30 + 2)
	case sourceSymbol >= 0xffb0 && sourceSymbol <= 0xffb9:
		return int32(sourceSymbol - 0xffb0 + 73)
	case sourceSymbol >= 0x41 && sourceSymbol <= 0x5a:
		return int32(sourceSymbol - 0x41 + 13)
	case sourceSymbol >= 0x61 && sourceSymbol <= 0x7a:
		return int32(sourceSymbol - 0x61 + 13)
	case sourceSymbol >= 0xffbe && sourceSymbol <= 0xffc9:
		return int32(sourceSymbol - 0xffbe + 59)
	}
	switch sourceSymbol {
	case 0xff1b:
		return 1
	case 0x29:
		return 2
	case 0x21:
		return 3
	case 0x26, 0x40:
		return 4
	case 0x23:
		return 5
	case 0x24:
		return 6
	case 0x25:
		return 7
	case 0x2a:
		return 10
	case 0x28:
		return 11
	case 0x5f:
		return 12
	case 0x3c, 0x3d, 0xffbd:
		return 39
	case 0xff08:
		return 40
	case 0xff09:
		return 41
	case 0x5b, 0x7b:
		return 42
	case 0x5d, 0x7d:
		return 43
	case 0xff0d:
		return 44
	case 0xffe3:
		return 45
	case 0x22, 0x27:
		return 47
	case 0x3b:
		return 46
	case 0x60, 0x7e:
		return 48
	case 0xffe1:
		return 49
	case 0x5c, 0x7c:
		return 50
	case 0x2c:
		return 51
	case 0x2e, 0x3e:
		return 52
	case 0x3f:
		return 53
	case 0xffe2:
		return 54
	case 0xd7, 0xffaa:
		return 55
	case 0xffe9:
		return 56
	case 0x20:
		return 57
	case 0xff14:
		return 72
	case 0xff9e:
		return 73
	case 0xff9c:
		return 74
	case 0xff99:
		return 75
	case 0xff9b:
		return 76
	case 0xff96:
		return 77
	case 0xff0b:
		return 78
	case 0xff98:
		return 79
	case 0xff95:
		return 80
	case 0xff97:
		return 81
	case 0xff9a:
		return 82
	case 0x2d, 0xffad:
		return 83
	case 0x2b, 0xffab:
		return 84
	case 0xff9f, 0xffae:
		return 85
	case 0x3a:
		return 89
	case 0xffe4:
		return 91
	case 0x2f, 0xffaf:
		return 95
	case 0xff15, 0xff61:
		return 96
	case 0xffea:
		return 97
	case 0xff13, 0xff6b:
		return 98
	case 0xff50:
		return 99
	case 0xff52:
		return 100
	case 0xff55:
		return 101
	case 0xff51:
		return 102
	case 0xff53:
		return 103
	case 0xff57:
		return 104
	case 0xff54:
		return 105
	case 0xff56:
		return 106
	case 0xff63:
		return 107
	case 0xffff:
		return 108
	default:
		return 0
	}
}

func AdjustGameInputType(inputType *int32, extended bool, diagnostic func(before, after int32)) {
	before := *inputType
	if before == 44 || before == 95 {
		extended = !extended
	}
	if extended {
		return
	}
	switch before {
	case 44:
		*inputType = 90
	case 99:
		*inputType = 80
	case 100:
		*inputType = 81
	case 101:
		*inputType = 82
	case 102:
		*inputType = 77
	case 103:
		*inputType = 79
	case 104:
		*inputType = 74
	case 105:
		*inputType = 75
	case 106:
		*inputType = 76
	case 107:
		*inputType = 73
	case 108:
		*inputType = 85
	}
	after := *inputType
	if after != before {
		diagnostic(before, after)
	}
}
