//go:build bts319 && linux && amd64 && cgo

package session

import "bonasusx5/internal/gamecore"

type InterfaceVisibility int32

const (
	InterfaceShow InterfaceVisibility = iota
	InterfaceHide
	InterfaceHideAll
	InterfaceMinimapOnly
	InterfaceAdvancedStart
)

func (h *services) showInterface() InterfaceVisibility {
	if h.cityScreen {
		return InterfaceShow
	}
	return h.storedVisibility
}
func (h *services) setShowInterface(mode InterfaceVisibility) {
	if h.advancedStart && mode != InterfaceAdvancedStart {
		return
	}
	old := h.showInterface()
	h.storedVisibility = mode
	if h.showInterface() == old {
		return
	}
	h.invalidateInterface()
}

func (h *services) interfaceVisibilityKey(k InterfaceKey) bool {
	if !k.Down || k.InputType != 21 || (!k.Ctrl && !k.Alt) {
		return false
	}
	mode := InterfaceShow
	if h.showInterface() == InterfaceShow {
		mode = InterfaceHideAll
		if k.Ctrl {
			mode = InterfaceHide
		}
	}
	h.setShowInterface(mode)
	return true
}

func (h *services) invalidateInterface() {
	for _, bit := range [...]int32{3, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 23, 24, 25, 17} {
		h.setDirty(bit, true)
	}
}
func InvalidateInterface(p gamecore.Provider) error {
	if e := Check(p); e != nil {
		return e
	}
	activeClient.Load().host.invalidateInterface()
	return nil
}

func ShowInterface(p gamecore.Provider) (InterfaceVisibility, error) {
	if err := Check(p); err != nil {
		return 0, err
	}
	return activeClient.Load().host.showInterface(), nil
}
func SetShowInterface(p gamecore.Provider, mode InterfaceVisibility) error {
	if err := Check(p); err != nil {
		return err
	}
	activeClient.Load().host.setShowInterface(mode)
	return nil
}
