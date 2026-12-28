// SPDX-License-Identifier: MIT
package nap

func (s *currentFloatState) sampleCompact(at float32) (float32, bool, error) {
	if at == s.last {
		return s.value, true, nil
	}
	raw := s.source.compact
	if raw.Handle != 0xffff {
		normalized := currentCompactTime(at, raw.KFSplineSource)
		if err := s.compact.sample(normalized, raw.Handle, raw.Bias, raw.Multiplier, 1,
			func(_ int, value float32) { s.value = value }); err != nil {
			return s.value, false, err
		}
	}
	s.last = at
	return s.value, true, nil
}

func (s *currentPoint3State) sampleCompact(at float32) ([3]float32, bool, error) {
	if at == s.last {
		return s.value, true, nil
	}
	raw := s.source.compact
	if raw.Handle != 0xffff {
		var value [3]float32
		normalized := currentCompactTime(at, raw.KFSplineSource)
		if err := s.compact.sample(normalized, raw.Handle, raw.Bias, raw.Multiplier, 3,
			func(index int, component float32) { value[index] = component }); err != nil {
			return s.value, false, err
		}
		s.value = value
	}
	s.last = at
	return s.value, true, nil
}

func (s *currentTransformState) sampleCompact(at float32, output *KFTransform) (bool, error) {
	raw := s.source.compact
	if at != s.last {
		normalized := currentCompactTime(at, raw.KFSplineSource)
		if raw.Handles[0] != 0xffff {
			var value [3]float32
			if err := s.compact.sample(normalized, raw.Handles[0], raw.Ranges[0], raw.Ranges[1], 3,
				func(index int, component float32) { value[index] = component }); err != nil {
				return false, err
			}
			s.value.Translation = value
		}
		if raw.Handles[1] != 0xffff {
			var value [4]float32
			if err := s.compact.sample(normalized, raw.Handles[1], raw.Ranges[2], raw.Ranges[3], 4,
				func(index int, component float32) { value[index] = component }); err != nil {
				return false, err
			}

			s.value.Rotation = currentQuaternionNormalize(value)
		}
		if raw.Handles[2] != 0xffff {
			var value float32
			if err := s.compact.sample(normalized, raw.Handles[2], raw.Ranges[4], raw.Ranges[5], 1,
				func(_ int, component float32) { value = component }); err != nil {
				return false, err
			}
			s.value.Scale = value
		}
	}
	*output = s.value
	valid := s.value.Scale != currentBlendUnset ||
		s.value.Rotation[1] != currentBlendUnset || s.value.Translation[0] != currentBlendUnset
	if valid && at != s.last {
		s.last = at
	}
	return valid, nil
}
