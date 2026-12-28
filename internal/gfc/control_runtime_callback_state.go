package gfc

import "errors"

var errControlRuntimeCallbackState = errors.New("callback state requires its actual physical base and mutable link")

type controlRuntimeCallbackState interface {
	CallbackStateLink10() controlRuntimeCallbackStateLink
	StoreCallbackStateWord(offset, value uint32)
}
type controlRuntimeCallbackStateLink interface {
	CallbackLinkWord28() uint32
	CallbackLinkWord08() uint32
	StoreCallbackLinkWord1CZero()
	ReleaseCallbackLinkZero() error
}

func initializeControlRuntimeCallbackStateFields(state controlRuntimeCallbackState) error {
	if state == nil {
		return errControlRuntimeCallbackState
	}
	state.StoreCallbackStateWord(0x18, 3)
	state.StoreCallbackStateWord(0x14, 0)
	state.StoreCallbackStateWord(0x20, 0)
	state.StoreCallbackStateWord(0x24, 0)
	state.StoreCallbackStateWord(0x30, 0)
	state.StoreCallbackStateWord(0x00, 0xaf2dac)
	state.StoreCallbackStateWord(0x04, 0xaf2da0)
	state.StoreCallbackStateWord(0x1c, 1)
	state.StoreCallbackStateWord(0x28, 1)
	state.StoreCallbackStateWord(0x2c, 1)
	state.StoreCallbackStateWord(0x34, 0x00ffffff)
	return nil
}

func disposeControlRuntimeCallbackState(state controlRuntimeCallbackState) (err error) {
	if state == nil {
		return errControlRuntimeCallbackState
	}
	captured := state.CallbackStateLink10()
	state.StoreCallbackStateWord(0x00, 0xaacbc0)
	state.StoreCallbackStateWord(0x04, 0xab4d58)
	defer func() {
		state.StoreCallbackStateWord(0x04, 0xae4e7c)
		state.StoreCallbackStateWord(0x00, 0xae4d40)
	}()
	if captured == nil {
		return nil
	}
	if captured.CallbackLinkWord28() != 0 {
		err = detachControlRuntimeCallbackLink(captured)
	}
	fresh := state.CallbackStateLink10()
	if fresh == nil {
		return errors.Join(err, errControlRuntimeCallbackState)
	}
	fresh.StoreCallbackLinkWord1CZero()
	fresh = state.CallbackStateLink10()
	if fresh == nil {
		return errors.Join(err, errControlRuntimeCallbackState)
	}
	if fresh.CallbackLinkWord08() == 0 {
		err = errors.Join(err, fresh.ReleaseCallbackLinkZero())
	}
	return err
}
