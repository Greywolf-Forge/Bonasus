package gfc

import "errors"

var errControlRuntimeConstructorWords = errors.New("runtime constructor requires actual borrowed DWORD storage")

type controlRuntimeConstructorWords interface {
	ReadConstructorWord(offset uint32) (uint32, error)
	StoreConstructorWord(offset, bits uint32) error
}

func initializeControlRuntimeConstructorSeed(words controlRuntimeConstructorWords, offset, first, fallback uint32) error {
	if words == nil {
		return errControlRuntimeConstructorWords
	}
	seed, err := words.ReadConstructorWord(offset + 4)
	if err != nil {
		return err
	}
	if err := words.StoreConstructorWord(offset, 0xae4e7c); err != nil {
		return err
	}
	matched := seed == 0x56471e89
	if matched {
		second, err := words.ReadConstructorWord(offset + 8)
		if err != nil {
			return err
		}
		matched = second == 0x9fe1234a
	}
	value, flag := fallback, uint32(0)
	if matched {
		value, flag = first, 1
	}
	if err := words.StoreConstructorWord(offset+4, flag); err != nil {
		return err
	}
	if !matched && value == 0 {
		value = 0xbeeabc
	}
	return words.StoreConstructorWord(offset+8, value)
}

func constructControlRuntimeConstructorBase(words controlRuntimeConstructorWords) error {
	if words == nil {
		return errControlRuntimeConstructorWords
	}
	if err := words.StoreConstructorWord(0, 0xaf1cb4); err != nil {
		return err
	}
	if err := initializeControlRuntimeConstructorSeed(words, 4, 0xbebc84, 0xbebc7c); err != nil {
		return err
	}
	for _, word := range [...][2]uint32{{4, 0xaacb50}, {0x10, 0}, {4, 0xab4d58}, {0, 0xaacbc0}} {
		if err := words.StoreConstructorWord(word[0], word[1]); err != nil {
			return err
		}
	}
	return nil
}
