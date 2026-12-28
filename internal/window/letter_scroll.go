//go:build libgodot && linux && amd64 && cgo

package window

func (w *Window) SetLetterScroll(on bool) { w.letterScroll = on }

func ScrollKeyToken(e GroundEvent) string {
	if e.Alt || e.Ctrl || e.Shift {
		return ""
	}
	switch e.Key {
	case "KB_W":
		return "KB_UP"
	case "KB_A":
		return "KB_LEFT"
	case "KB_S":
		return "KB_DOWN"
	case "KB_D":
		return "KB_RIGHT"
	}
	return ""
}
