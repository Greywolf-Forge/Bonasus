// SPDX-License-Identifier: MIT
package nap

import (
	"strings"

	"bonasusx5/internal/pc24"
)

func currentSequenceMorphCompatible(a, b []NIFTextKey) bool {
	contains := func(keys []NIFTextKey, value string) bool {
		for _, key := range keys {
			if currentSequenceText(key.Value) == value {
				return true
			}
		}
		return false
	}
	matched := func(from, to []NIFTextKey) bool {
		any := false
		for _, key := range from {
			value := currentSequenceText(key.Value)
			if !strings.HasPrefix(value, "morph:") {
				continue
			}
			any = true
			if !contains(to, value) {
				return false
			}
		}
		return any
	}

	return matched(b, a) && matched(a, b)
}

func currentSequenceText(value string) string {
	if n := strings.IndexByte(value, 0); n >= 0 {
		return value[:n]
	}
	return value
}

func currentSequenceMorphTime(to *KFSequence, toKeys []NIFTextKey, from *KFSequence, fromKeys []NIFTextKey, fromTime *currentSequenceTime, input float32) (float64, error) {
	if to == nil || from == nil || fromTime == nil {
		return 0, unsupportedCurrent("linked sequence lacks its retained source clock")
	}

	mapped, err := fromTime.mapInput(from, input, false)
	if err != nil {
		return 0, err
	}
	first, last, left, right := -1, -1, -1, -1
	for index, key := range fromKeys {
		if !strings.HasPrefix(currentSequenceText(key.Value), "morph:") {
			continue
		}
		if first < 0 {
			first = index
		}
		last = index

		if key.Time < mapped {
			left = index
		} else if right < 0 {
			right = index
		}
	}
	if first < 0 {
		return 0, unsupportedCurrent("linked sequence has no morph: markers")
	}
	var lower, upper float64
	wrappedAfter := right < 0
	switch {
	case wrappedAfter:
		right = first
		lower = float64(fromKeys[left].Time)
		upper = pc24.Add(pc24.Sub(float64(from.Stop), float64(from.Start)), float64(fromKeys[right].Time))
	case left < 0:
		left = last
		lower = pc24.Add(pc24.Sub(float64(from.Start), float64(from.Stop)), float64(fromKeys[left].Time))
		upper = float64(fromKeys[right].Time)
	default:
		lower, upper = float64(fromKeys[left].Time), float64(fromKeys[right].Time)
	}

	ratio := pc24.Div(pc24.Sub(float64(mapped), lower), pc24.Sub(upper, lower))
	leftLabel, rightLabel := currentSequenceText(fromKeys[left].Value), currentSequenceText(fromKeys[right].Value)
	toLeft, toRight := -1, -1
	for index, key := range toKeys {
		label := currentSequenceText(key.Value)
		if toLeft < 0 && label == leftLabel {
			toLeft = index
		}
		if toRight < 0 && label == rightLabel {
			toRight = index
		}
		if toLeft >= 0 && toRight >= 0 {
			break
		}
	}
	if toLeft < 0 || toRight < 0 {
		return 0, unsupportedCurrent("linked sequence lacks a required matching morph: marker")
	}
	duration := pc24.Sub(float64(to.Stop), float64(to.Start))
	receiverLower := toKeys[toLeft].Time
	upper = float64(toKeys[toRight].Time)
	if toLeft == toRight {
		if wrappedAfter {
			upper = pc24.Add(upper, duration)
		} else {

			receiverLower = float32(pc24.Sub(float64(receiverLower), duration))
		}
	} else if float64(receiverLower) > upper {
		upper = pc24.Add(upper, duration)
	}
	result := pc24.Add(pc24.Mul(pc24.Sub(upper, float64(receiverLower)), ratio), float64(receiverLower))

	if result < float64(to.Start) {
		result = pc24.Add(result, duration)
	} else if result > float64(to.Stop) {
		result = pc24.Sub(result, duration)
	}
	return result, nil
}
