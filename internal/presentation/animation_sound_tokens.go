// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"strings"
)

func DispatchAnimationSoundTokens(payload string, receive func(string) error) error {
	if receive == nil {
		return errors.New("animation SOUND has no reached sound receiver")
	}
	if at := strings.IndexByte(payload, 0); at >= 0 {
		payload = payload[:at]
	}
	count := strings.Count(payload, ",") + 1
	remaining := payload
	for range count {
		remaining = normalizeAnimationSoundToken(remaining)
		token := remaining
		if comma := strings.IndexByte(remaining, ','); comma > 0 {
			token = remaining[:comma]
			needle := token + ","
			for {
				at := strings.Index(remaining, needle)
				if at < 0 {
					break
				}
				remaining = remaining[:at] + remaining[at+len(needle):]
			}
		}
		if err := receive(token); err != nil {
			return err
		}
	}
	return nil
}

func normalizeAnimationSoundToken(value string) string {
	value = strings.Trim(strings.ReplaceAll(value, "\t", " "), " ")
	for pos := strings.LastIndexByte(value, ' '); pos >= 0; {
		before := pos - 1
		for before >= 0 && value[before] == ' ' {
			before--
		}
		eraseStart, eraseCount := before+1, pos-before-1
		value = value[:eraseStart] + value[eraseStart+eraseCount:]
		if before <= 0 {
			break
		}
		pos = strings.LastIndexByte(value[:before-1], ' ')
	}
	return value
}
