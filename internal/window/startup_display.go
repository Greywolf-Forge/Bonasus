package window

import (
	"errors"
	"slices"
)

func (o Output) InitialMode(profile, debug Mode) (Mode, error) {
	desktop := Mode{Width: o.Bounds.Width, Height: o.Bounds.Height}
	if desktop.Width < 1 || desktop.Height < 1 {
		return Mode{}, errors.New("invalid primary display bounds")
	}
	request := profile
	if debug.OverridesProfile() {
		request = debug
	} else if request.Width < 1 || request.Height < 1 {
		w, h := int64(desktop.Width), int64(desktop.Height)
		switch {
		case w*720 == h*1280:
			request = Mode{Width: 1280, Height: 720}
		case w*1280 == h*720:
			request = Mode{Width: 720, Height: 1280}
		case w*1024 == h*768:
			request = Mode{Width: 768, Height: 1024}
		default:
			request = Mode{Width: 1024, Height: 768}
		}
	}
	modes := eligibleModes(o.Modes)
	if len(modes) == 0 {

		return Mode{}, errors.New("output offers no BTS resolution modes")
	}
	if slices.Contains(modes, request) || (debug.Width > 0 && debug.Height > 0) {
		return request, nil
	}
	return modes[0], nil
}

func FitWindowedSize(desired Mode, usable Bounds, frameInsets [4]int) Mode {
	if desired.Width < 1 || desired.Height < 1 || usable.Width < 1 || usable.Height < 1 {
		return desired
	}
	maxW := usable.Width - max(0, frameInsets[0]) - max(0, frameInsets[1])
	maxH := usable.Height - max(0, frameInsets[2]) - max(0, frameInsets[3])
	if maxW < 1 || maxH < 1 {
		maxW, maxH = usable.Width, usable.Height
	}
	if desired.Width <= maxW && desired.Height <= maxH {
		return desired
	}
	if int64(desired.Width)*int64(maxH) >= int64(maxW)*int64(desired.Height) {
		return Mode{
			Width:  maxW,
			Height: max(1, int(int64(maxW)*int64(desired.Height)/int64(desired.Width))),
		}
	}
	return Mode{
		Width:  max(1, int(int64(maxH)*int64(desired.Width)/int64(desired.Height))),
		Height: maxH,
	}
}

func FitWindowedOrigin(origin [2]int, client Mode, usable Bounds, frameInsets [4]int) (x, y int, moved bool) {
	if client.Width < 1 || client.Height < 1 || usable.Width < 1 || usable.Height < 1 {
		return origin[0], origin[1], false
	}
	left, right, top, bottom := max(0, frameInsets[0]), max(0, frameInsets[1]), max(0, frameInsets[2]), max(0, frameInsets[3])
	minX := usable.X + left
	maxX := max(minX, usable.X+usable.Width-right-client.Width)
	minY := usable.Y + top
	maxY := max(minY, usable.Y+usable.Height-bottom-client.Height)
	x = min(max(origin[0], minX), maxX)
	y = min(max(origin[1], minY), maxY)
	return x, y, x != origin[0] || y != origin[1]
}
