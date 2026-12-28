// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"strings"

	"bonasusx5/internal/nap"
)

type AnimationTextServices struct {
	End      func(nap.CurrentAnimationEvent) error
	Disabled func() (bool, error)
	Command  func(UnitTextCommand) error
}

func DispatchAnimationText(event nap.CurrentAnimationEvent, services AnimationTextServices) error {
	text := event.Text
	if at := strings.IndexByte(text, 0); at >= 0 {
		text = text[:at]
	}

	for _, raw := range strings.FieldsFunc(text, func(c rune) bool { return c == ';' || c == '|' || c == '\n' }) {
		command := strings.TrimLeft(raw, " ")
		if strings.HasPrefix(command, "start") {
			continue
		}
		if strings.HasPrefix(command, "end") {
			if services.End != nil {
				if err := services.End(event); err != nil {
					return err
				}
			}
			continue
		}
		kind, payload := UnitTextCommandKind(0), ""
		if rest, ok := strings.CutPrefix(command, "SOUND:"); ok {
			kind, payload = UnitTextSound, rest
		} else if rest, ok := strings.CutPrefix(command, "EFFECT:"); ok {
			kind, payload = UnitTextEffect, rest
		} else if rest, ok := strings.CutPrefix(command, "Effect:"); ok {
			kind, payload = UnitTextEffect, rest
		}
		if kind == 0 {
			continue
		}
		if services.Disabled == nil {
			return errors.New("animation TextKey lacks its actual callback-disabled state")
		}
		disabled, err := services.Disabled()
		if err != nil {
			return err
		}
		if disabled {
			continue
		}
		if services.Command == nil {
			return errors.New("animation TextKey reached an unavailable SOUND/EFFECT receiver")
		}
		if err := services.Command(UnitTextCommand{Kind: kind, Payload: payload, Source: raw, Event: event}); err != nil {
			return err
		}
	}
	return nil
}
