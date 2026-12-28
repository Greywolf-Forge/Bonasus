// SPDX-License-Identifier: MIT
package gfc

func clearControlRuntimeVectorFooter(words controlRuntimeConstructorWords) error {
	if words == nil {
		return errControlRuntimeConstructorWords
	}
	if err := words.StoreConstructorWord(4, 0); err != nil {
		return err
	}
	if err := words.StoreConstructorWord(8, 0); err != nil {
		return err
	}
	return words.StoreConstructorWord(12, 0)
}

func (s *controlRuntimeNotificationScratch) ReadConstructorWord(offset uint32) (uint32, error) {
	if s == nil || offset&3 != 0 || offset >= 16 {
		return 0, errControlRuntimeConstructorWords
	}
	return s.words[offset/4].raw32()
}

func (s *controlRuntimeNotificationScratch) StoreConstructorWord(offset, value uint32) error {
	if s == nil || offset&3 != 0 || offset >= 16 {
		return errControlRuntimeConstructorWords
	}
	s.words[offset/4] = controlRuntimeKnownWord(value)
	return nil
}
