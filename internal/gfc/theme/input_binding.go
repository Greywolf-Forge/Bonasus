package theme

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
)

var ErrInputBindingUnsupported = errors.New("unsupported GInputBinding expression")

type InputBindingRecord struct {
	Descriptor           string
	Code, Required, Mask uint32
}

type InputBinding struct{ records []InputBindingRecord }

func (b InputBinding) Records() []InputBindingRecord { return slices.Clone(b.records) }

func (b InputBinding) Match(descriptor string, code, flags uint32) bool {
	for _, r := range b.records {
		if r.Descriptor == descriptor && r.Code == code && flags&r.Mask == r.Required {
			return true
		}
	}
	return false
}

func (s Style) InputBinding(property string) (InputBinding, bool, error) {
	if s.registry == nil {
		return InputBinding{}, false, errors.New("input binding requires the mounted theme")
	}
	if _, found, err := s.registry.find(s.Name, property); err != nil || !found {
		return InputBinding{}, found, err
	}
	v, err := s.registry.resolve(s.Name, property)
	if err != nil {
		return InputBinding{}, true, err
	}
	b, err := s.decodeInputBinding(v)
	if err != nil {
		return InputBinding{}, true, fmt.Errorf("%s[%s]: %w", s.Name, property, err)
	}
	return b, true, nil
}

func (s Style) inputArgument(v value) (value, error) {
	if v.kind == symbolValue {
		if _, found, err := s.registry.find(s.Name, v.name); err != nil || found {
			if err != nil {
				return value{}, err
			}
			return s.registry.resolve(s.Name, v.name)
		}
		return v, nil
	}
	return s.registry.evaluate(s.Name, v)
}

func (s Style) decodeInputBinding(v value) (InputBinding, error) {
	if v.kind != call || v.name != "GInputBinding" || len(v.args) == 0 {
		return InputBinding{}, errors.New("expected nonempty GInputBinding")
	}

	var records []InputBindingRecord
	for i := 0; i < len(v.args); {
		start := i
		event, err := s.inputArgument(v.args[i])
		if err != nil {
			return InputBinding{}, err
		}
		names, err := atoms(event, "GPropertyId")
		if err != nil || len(names) != 1 {
			return InputBinding{}, fmt.Errorf("argument %d requires one GPropertyId", i+1)
		}
		r := InputBindingRecord{Descriptor: names[0]}
		i++
		if i == len(v.args) {
			return InputBinding{}, fmt.Errorf("argument %d binding lacks its code", start+1)
		}
		code, err := s.inputArgument(v.args[i])
		if err != nil {
			return InputBinding{}, err
		}
		switch r.Descriptor {
		case "GFC_Input_Keyboard_Message_OnKeyDown", "GFC_Input_Keyboard_Message_OnKeyUp":
			if code.kind == literal {
				return InputBinding{}, fmt.Errorf("%w: quoted key identifier", ErrInputBindingUnsupported)
			}
			if code.kind != symbolValue {
				return InputBinding{}, fmt.Errorf("argument %d requires a key identifier", i+1)
			}
			var known bool
			r.Code, known = inputKeyIdentifiers[code.name]
			if !known {

				r.Code = 0x10000000
			}
			if r.Code == ^uint32(0) {
				return InputBinding{}, fmt.Errorf("argument %d is the invalid VoidSymbol", i+1)
			}
		case "GFC_Input_Keyboard_Message_OnKeyChar":
			if code.kind != numberValue {
				return InputBinding{}, fmt.Errorf("argument %d requires an integer character", i+1)
			}
			n, err := strconv.ParseInt(code.name, 10, 64)
			if err != nil || uint32(n) == ^uint32(0) {
				return InputBinding{}, fmt.Errorf("argument %d has an invalid character", i+1)
			}
			r.Code = uint32(n)
		case "GFC_Input_Mouse_Message_OnDown", "GFC_Input_Mouse_Message_OnUp", "GFC_Input_Mouse_Message_OnDblClick":
			if code.kind == numberValue {
				n, err := strconv.ParseInt(code.name, 10, 64)
				if err != nil || n < 0 || n > 7 {
					return InputBinding{}, fmt.Errorf("argument %d mouse button must be0..7", i+1)
				}
				r.Code = uint32(n)
			} else if code.kind == symbolValue {
				var known bool
				r.Code, known = inputMouseIdentifiers[code.name]
				if !known {
					return InputBinding{}, fmt.Errorf("argument %d has an unknown mouse button", i+1)
				}
			} else {
				return InputBinding{}, fmt.Errorf("argument %d requires a mouse identifier or integer", i+1)
			}
		default:
			return InputBinding{}, fmt.Errorf("%w: descriptor %s", ErrInputBindingUnsupported, r.Descriptor)
		}
		i++
		for _, field := range []*uint32{&r.Required, &r.Mask} {
			if i == len(v.args) {
				break
			}
			arg, err := s.inputArgument(v.args[i])
			if err != nil {
				return InputBinding{}, err
			}
			if arg.kind == call && arg.name == "GPropertyId" {
				break
			}
			*field, err = s.inputModifiers(arg)
			if err != nil {
				return InputBinding{}, fmt.Errorf("argument %d: %w", i+1, err)
			}
			i++
		}
		records = append(records, r)
	}
	return InputBinding{records: records}, nil
}

func (s Style) inputModifiers(v value) (uint32, error) {
	if v.kind == symbolValue {
		if bits, found := inputModifierIdentifiers[v.name]; found {
			return bits, nil
		}
		return 0, fmt.Errorf("unknown input modifier %s", v.name)
	}
	if v.kind != call || v.name != "GFlags" {
		return 0, errors.New("input modifier must be an identifier or GFlags")
	}
	if len(v.args) < 2 || v.args[0].kind != symbolValue || v.args[0].name != "GKeyModifier" {
		return 0, fmt.Errorf("%w: qualified flags require GFlags(GKeyModifier, modifiers...)", ErrInputBindingUnsupported)
	}
	var bits uint32
	for _, raw := range v.args[1:] {
		arg, err := s.inputArgument(raw)
		if err != nil {
			return 0, err
		}
		if arg.kind != symbolValue {
			return 0, fmt.Errorf("%w: nonidentifier GKeyModifier member", ErrInputBindingUnsupported)
		}
		bit, found := inputModifierIdentifiers[arg.name]
		if !found {
			return 0, fmt.Errorf("unknown input modifier %s", arg.name)
		}
		bits |= bit
	}
	return bits, nil
}
