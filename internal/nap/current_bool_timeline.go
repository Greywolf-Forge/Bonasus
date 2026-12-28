// SPDX-License-Identifier: MIT
package nap

func (s *currentBoolState) sampleTimeline(keys *KFTrack, at float32) (bool, bool, error) {
	if at == s.last {
		if s.value == 2 {
			return false, false, nil
		}
		return s.value != 0, true, nil
	}
	if keys != nil && len(keys.Keys) != 0 {

		s.previousKey = s.key
		raw, err := sourceBoolKey(keys.Keys, at, &s.key)
		if err != nil {
			return false, false, err
		}
		value := raw
		if raw == s.lastRaw {
			opposite := byte(0)
			if raw == 0 {
				opposite = 1
			}
			hasOpposite := func(first, end int) bool {
				for i := first; i < end && i < len(keys.Keys); i++ {
					if byte(keys.Keys[i].Value[0]) == opposite {
						return true
					}
				}
				return false
			}
			if s.previousKey == s.key || s.previousKey+1 <= s.key {
				if hasOpposite(s.previousKey+1, s.key) {
					value = opposite
				}
			} else if hasOpposite(s.previousKey+1, len(keys.Keys)) || hasOpposite(0, s.key) {
				value = opposite
			}
		}
		s.value = 0
		if value != 0 {
			s.value = 1
		}
		s.lastRaw = raw
	}
	if s.value == 2 {
		return false, false, nil
	}
	s.last = at
	return s.value != 0, true, nil
}
