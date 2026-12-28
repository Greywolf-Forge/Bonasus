package theme

import "fmt"

type ButtonPhase uint8

const (
	ButtonPhaseNone ButtonPhase = iota
	ButtonPhasePress
	ButtonPhaseRelease
	ButtonPhaseCancel
	ButtonPhaseExecute
)

type ButtonBindings struct {
	press, release, cancel, execute InputBinding
}

func (s Style) ButtonBindings() (ButtonBindings, error) {
	var b ButtonBindings
	for _, p := range []struct {
		name string
		dst  *InputBinding
	}{
		{"GFC_Control_Button_Binding_ButtonPress", &b.press},
		{"GFC_Control_Button_Binding_ButtonRelease", &b.release},
		{"GFC_Control_Button_Binding_ButtonCancel", &b.cancel},
		{"GFC_Control_Button_Binding_ButtonExecute", &b.execute},
	} {
		value, _, err := s.InputBinding(p.name)
		if err != nil {
			return ButtonBindings{}, fmt.Errorf("button binding %s: %w", p.name, err)
		}
		*p.dst = value
	}
	return b, nil
}

func (b ButtonBindings) Pointer(descriptor string, code, modifiers uint32) ButtonPhase {
	if b.press.Match(descriptor, code, modifiers) {
		return ButtonPhasePress
	}
	if b.release.Match(descriptor, code, modifiers) {
		return ButtonPhaseRelease
	}
	return ButtonPhaseNone
}

func keyboardBinding(b InputBinding, key uint32, character uint16, modifiers uint32, down bool) bool {
	if character != 0 && b.Match("GFC_Input_Keyboard_Message_OnKeyChar", uint32(character), modifiers) {
		return true
	}
	event := "GFC_Input_Keyboard_Message_OnKeyUp"
	if down {
		event = "GFC_Input_Keyboard_Message_OnKeyDown"
	}
	return b.Match(event, key, modifiers)
}

func (b ButtonBindings) Keyboard(key uint32, character uint16, modifiers uint32, down bool) ButtonPhase {
	if keyboardBinding(b.press, key, character, modifiers, down) {
		return ButtonPhasePress
	}
	if keyboardBinding(b.release, key, character, modifiers, down) {
		return ButtonPhaseRelease
	}
	if keyboardBinding(b.cancel, key, character, modifiers, down) {
		return ButtonPhaseCancel
	}
	if keyboardBinding(b.execute, key, character, modifiers, down) {
		return ButtonPhaseExecute
	}
	return ButtonPhaseNone
}

func (b ButtonBindings) CancelKeyboard(key uint32, character uint16, modifiers uint32, down bool) bool {
	return keyboardBinding(b.cancel, key, character, modifiers, down)
}
