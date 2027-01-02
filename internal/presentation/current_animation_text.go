// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"iter"
	"strings"

	"bonasusx5/internal/nap"
)

type AnimationTextServices struct {
	End      func(nap.CurrentAnimationEvent) error
	Disabled func() (bool, error)
	Command  func(UnitTextCommand) error
}

type AnimationTextToken struct {
	End             bool
	Kind            UnitTextCommandKind
	Source, Payload string
}

func AnimationTextTokens(text string) iter.Seq[AnimationTextToken] {
	return func(yield func(AnimationTextToken) bool) {
		if at := strings.IndexByte(text, 0); at >= 0 {
			text = text[:at]
		}

		for _, raw := range strings.FieldsFunc(text, func(c rune) bool { return c == ';' || c == '|' || c == '\n' }) {
			command := strings.TrimLeft(raw, " ")
			if strings.HasPrefix(command, "start") {
				continue
			}
			if strings.HasPrefix(command, "end") {
				if !yield(AnimationTextToken{End: true, Source: raw}) {
					return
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
			if !yield(AnimationTextToken{Kind: kind, Payload: payload, Source: raw}) {
				return
			}
		}
	}
}

func AnimationEffectNames(payload string) (string, string, bool) {
	colon := strings.IndexByte(payload, ':')
	if colon <= 0 {
		return "", "", false
	}
	return payload[:colon], strings.Trim(payload[colon+1:], " \t\r\n\v\f"), true
}

func MissingEffectIdentifier(name string) (string, bool) {
	key, ok := strings.CutSuffix(name, ",")
	if !ok || key == "" {
		return "", false
	}
	for i := range len(key) {
		b := key[i]
		if b != '_' && !(b >= 'a' && b <= 'z') && !(b >= 'A' && b <= 'Z') && !(b >= '0' && b <= '9') {
			return "", false
		}
	}
	return key, true
}

func DispatchAnimationText(event nap.CurrentAnimationEvent, services AnimationTextServices) error {
	for token := range AnimationTextTokens(event.Text) {
		if token.End {
			if services.End != nil {
				if err := services.End(event); err != nil {
					return err
				}
			}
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
		if err := services.Command(UnitTextCommand{Kind: token.Kind, Payload: token.Payload, Source: token.Source, Event: event}); err != nil {
			return err
		}
	}
	return nil
}
