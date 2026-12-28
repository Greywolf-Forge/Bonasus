package gfc

import (
	"encoding/binary"
	"errors"
)

var (
	errControlRuntimeNotification     = errors.New("Control notification requires the same physical owner, native32 addresses and live borrowed storage")
	errControlRuntimeNotificationSize = errors.New("Control notification vector exceeds its source DWORD size limit")
)

type controlRuntimeNotificationMemory interface {
	BorrowRuntimeNotificationBytes(address, size uint32) ([]byte, error)
	AllocateRuntimeNotificationBytes(size uint32) (uint32, error)
	FreeRuntimeNotificationBytes(address uint32) error
	RuntimeNotificationReference(address uint32) (controlRuntimeNotificationReference, error)
	RuntimeNotificationListener(address uint32) (controlRuntimeNotificationListener, error)
}

type controlRuntimeNotificationReference interface {
	RetainCallbackLink() error
	ReleaseCallbackLinkZero() error
}
type controlRuntimeNotificationListener interface {
	RuntimeNotification(mask uint32, second, first *controlRuntimeNotificationTemporary, payload uint32) error
}

type controlRuntimeNotificationRun struct {
	memory controlRuntimeNotificationMemory
}

func (r controlRuntimeNotificationRun) word(address uint32) (uint32, error) {
	if r.memory == nil || address == 0 {
		return 0, errControlRuntimeNotification
	}
	b, err := r.memory.BorrowRuntimeNotificationBytes(address, 4)
	if err != nil {
		return 0, err
	}
	if len(b) < 4 {
		return 0, errControlRuntimeNotification
	}
	return binary.LittleEndian.Uint32(b[:4]), nil
}
func (r controlRuntimeNotificationRun) store(address, value uint32) error {
	if r.memory == nil || address == 0 {
		return errControlRuntimeNotification
	}
	b, err := r.memory.BorrowRuntimeNotificationBytes(address, 4)
	if err != nil {
		return err
	}
	if len(b) < 4 {
		return errControlRuntimeNotification
	}
	binary.LittleEndian.PutUint32(b[:4], value)
	return nil
}

func (r controlRuntimeNotificationRun) constructPair(destination uint32, source func(uint32) (uint32, error)) (uint32, error) {
	if destination == 0 {
		return 0, nil
	}
	if source == nil {
		return destination, errControlRuntimeNotification
	}
	value, err := source(0)
	if err != nil {
		return destination, err
	}
	if err := r.store(destination, value); err != nil {
		return destination, err
	}
	value, err = source(4)
	if err != nil {
		return destination, err
	}
	return destination, r.store(destination+4, value)
}

func (r controlRuntimeNotificationRun) copyPairs(first, last, destination uint32) (uint32, error) {
	for first != last {
		_, err := r.constructPair(destination, func(offset uint32) (uint32, error) {
			return r.word(first + offset)
		})
		if err != nil {
			return destination, err
		}
		destination += 8
		first += 8
	}
	return destination, nil
}

func (r controlRuntimeNotificationRun) fillPairs(destination, count uint32, source *[2]uint32) (uint32, error) {
	start, requested := destination, count
	for count != 0 {
		_, err := r.constructPair(destination, func(offset uint32) (uint32, error) {
			if source == nil {
				return 0, errControlRuntimeNotification
			}
			return source[offset/4], nil
		})
		if err != nil {
			return destination, err
		}
		count--
		destination += 8
	}
	return start + requested*8, nil
}

type controlRuntimeNotificationScratch struct {
	words [4]controlRuntimeFrameWord
}

func (s *controlRuntimeNotificationScratch) initialize() {
	s.words[1] = controlRuntimeKnownWord(0)
	s.words[2] = controlRuntimeKnownWord(0)
	s.words[3] = controlRuntimeKnownWord(0)
}

func (s *controlRuntimeNotificationScratch) resizeEmpty(r controlRuntimeNotificationRun, count, descriptor uint32) (err error) {
	for i := 1; i != 4; i++ {
		word, readErr := s.words[i].raw32()
		if readErr != nil || word != 0 {
			return errors.Join(readErr, errControlRuntimeNotification)
		}
	}
	if count == 0 {
		return nil
	}
	if count > 0x1fffffff {

		return errControlRuntimeNotificationSize
	}
	pair := [2]uint32{descriptor, descriptor}
	address, err := r.memory.AllocateRuntimeNotificationBytes(count * 8)
	local := address
	defer func() {
		if local != 0 {
			err = errors.Join(err, r.memory.FreeRuntimeNotificationBytes(local))
		}
	}()
	if err != nil {
		return err
	}
	if address == 0 {
		return errControlRuntimeNotification
	}
	position, err := r.copyPairs(0, 0, address)
	if err != nil {
		return err
	}
	position, err = r.fillPairs(position, count, &pair)
	if err != nil {
		return err
	}
	if _, err := r.copyPairs(0, 0, position); err != nil {
		return err
	}

	s.words[3] = controlRuntimeKnownWord(address + count*8)
	s.words[2] = controlRuntimeKnownWord(address + count*8)
	s.words[1] = controlRuntimeKnownWord(address)
	local = 0
	return nil
}

func (s *controlRuntimeNotificationScratch) dispose(r controlRuntimeNotificationRun) (err error) {
	begin, err := s.words[1].raw32()
	if err != nil {
		return err
	}
	if begin != 0 {
		err = r.memory.FreeRuntimeNotificationBytes(begin)
	}

	clearErr := clearControlRuntimeVectorFooter(s)
	if err != nil {
		return err
	}
	return clearErr
}
