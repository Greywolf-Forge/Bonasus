package gfc

import "errors"

type controlRuntimeWrapperAllocation interface {
	controlRuntimeConstructorWords
	controlRuntimeWrapper
}

type controlRuntimeWrapperAllocator interface {
	AllocateRuntimeWrapperRaw5C() (controlRuntimeWrapperAllocation, error)

	FreeRuntimeWrapperRaw(controlRuntimeWrapperAllocation) error
}

func constructControlRuntimeWrapper(raw controlRuntimeWrapperAllocation) error {
	if err := constructControlRuntimeConstructorBase(raw); err != nil {
		return err
	}
	for _, word := range [...][2]uint32{
		{0, 0xab8950}, {4, 0xab8948},
		{0x40, 0}, {0x3c, 0}, {0x38, 0}, {0x44, 0},
		{0x4c, 0}, {0x50, 0}, {0x54, 0}, {0x58, 0},
	} {
		if err := raw.StoreConstructorWord(word[0], word[1]); err != nil {
			return err
		}
	}
	return nil
}

func createControlRuntimeWrapper5C(host controlRuntimeWrapperAllocator) (wrapper controlRuntimeWrapper, err error) {
	if host == nil {
		return nil, errControlRuntimeProvider
	}
	raw, allocErr := host.AllocateRuntimeWrapperRaw5C()
	if raw == nil {
		return nil, allocErr
	}
	constructed := false
	defer func() {
		if !constructed {
			err = errors.Join(err, host.FreeRuntimeWrapperRaw(raw))
		}
	}()
	if allocErr != nil {
		return nil, allocErr
	}
	for _, word := range [...][2]uint32{{8, 0x56471e89}, {12, 0x9fe1234a}} {
		if e := raw.StoreConstructorWord(word[0], word[1]); e != nil {
			return nil, e
		}
	}
	if e := constructControlRuntimeWrapper(raw); e != nil {
		return nil, e
	}
	constructed = true
	return raw, nil
}
