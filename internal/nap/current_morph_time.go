// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *currentMorphState) updateTime(clock *inlineState, source KFController, input float32, cache *InlineTimeCache, always bool) error {
	if s.data == nil {
		return nil
	}
	if clock == nil {
		return errors.New("Morph Update lacks its physical controller clock")
	}
	if source.Flags&0x20 != 0 {
		s.dirty = true
		clock.scaled = currentSequenceUnset
		return nil
	}
	_, changed, err := clock.checkTime(source, input, cache)
	if err != nil {
		return err
	}
	if changed || always {
		s.dirty = true
	}
	return nil
}
