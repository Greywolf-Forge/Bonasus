package gfc

import "errors"

type controlRuntimeCallbackDetachLink interface {
	controlRuntimeCallbackStateLink
	controlRuntimeNotificationReference
	StoreCallbackLinkWord08(value uint32)
	CallbackLinkAddress32() (uint32, error)
	CallbackLinkNotificationMemory() (controlRuntimeNotificationMemory, error)
}

type controlRuntimeNotificationTemporary struct {
	words [2]controlRuntimeFrameWord
}

func (t *controlRuntimeNotificationTemporary) ReadRuntimeNotificationWord(offset uint32) (uint32, error) {
	if t == nil || (offset != 0 && offset != 4) {
		return 0, errControlRuntimeNotification
	}
	return t.words[offset/4].raw32()
}
func (t *controlRuntimeNotificationTemporary) StoreRuntimeNotificationWord(offset, value uint32) error {
	if t == nil || (offset != 0 && offset != 4) {
		return errControlRuntimeNotification
	}
	t.words[offset/4] = controlRuntimeKnownWord(value)
	return nil
}

func (t *controlRuntimeNotificationTemporary) dispose(memory controlRuntimeNotificationMemory) (err error) {
	address, err := t.ReadRuntimeNotificationWord(4)
	if err != nil {
		return err
	}
	t.words[0] = controlRuntimeKnownWord(0xaac8d0)
	defer func() { t.words[0] = controlRuntimeKnownWord(0xae4d40) }()
	if address == 0 {
		return nil
	}
	reference, err := memory.RuntimeNotificationReference(address)
	if err != nil {
		return err
	}
	if reference == nil {
		return errControlRuntimeNotification
	}
	return reference.ReleaseCallbackLinkZero()
}

func detachControlRuntimeCallbackLink(captured controlRuntimeCallbackStateLink) (err error) {
	link, ok := captured.(controlRuntimeCallbackDetachLink)
	if !ok || link == nil {
		return errControlRuntimeNotification
	}
	address, err := link.CallbackLinkAddress32()
	if err != nil {
		return err
	}
	memory, err := link.CallbackLinkNotificationMemory()
	if err != nil {
		return err
	}
	if address == 0 || memory == nil {
		return errControlRuntimeNotification
	}
	var first, second controlRuntimeNotificationTemporary
	first.words[1] = controlRuntimeKnownWord(0)
	link.StoreCallbackLinkWord08(link.CallbackLinkWord08() + 1)
	first.words[0] = controlRuntimeKnownWord(0xaac8d0)
	second.words[0] = controlRuntimeKnownWord(0xaac8d0)
	second.words[1] = controlRuntimeKnownWord(address)
	defer func() {
		err = errors.Join(err, second.dispose(memory))
		err = errors.Join(err, first.dispose(memory))
		link.StoreCallbackLinkWord08(link.CallbackLinkWord08() - 1)
	}()
	if err := link.RetainCallbackLink(); err != nil {
		return err
	}

	return dispatchControlRuntimeNotification(link, memory, 0x2001, &second, &first)
}
