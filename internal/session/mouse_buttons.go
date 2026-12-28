//go:build bts319 && linux && amd64 && cgo

package session

func (i *InputState) SetHeldButtons(mask uint32) { i.buttons.Store(mask & 3) }
func (i *InputState) TakeGroundFocus() bool      { return i.requestGroundFocus.Swap(false) }
func (i *InputState) buttonMask() uint32 {
	if i == nil {
		return 0
	}
	if i.eventButtons != 0 {
		return i.eventButtons & 3
	}
	return i.buttons.Load()
}
func (i *InputState) withButton(button int, down bool) func() {
	old := i.eventButtons
	mask := i.buttonMask()
	bit := uint32(1) << (button - 1)
	if down {
		mask |= bit
	} else {
		mask &^= bit
	}
	i.eventButtons = 1<<31 | mask
	return func() { i.eventButtons = old }
}
