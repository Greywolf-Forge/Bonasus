package gfc

func (state controlRuntimeCallbackStateView) ReadConstructorWord(offset uint32) (uint32, error) {
	return state.ReadCallbackStateWord(offset)
}
func (state controlRuntimeCallbackStateView) StoreConstructorWord(offset, bits uint32) error {
	if offset >= 0x38 || offset&3 != 0 {
		return errControlRuntimeCallbackFrame
	}
	return state.frame.storeRaw32(state.offset+int32(offset), bits)
}

func initializeControlRuntimeCallbackSeed(state controlRuntimeCallbackStateView, first, fallback uint32) error {
	return initializeControlRuntimeConstructorSeed(state, 0, first, fallback)
}

func constructControlRuntimeCallbackBase(state controlRuntimeCallbackStateView) error {
	return constructControlRuntimeConstructorBase(state)
}

func constructControlRuntimeCallbackState(state controlRuntimeCallbackStateView) (constructed bool, err error) {
	if err := constructControlRuntimeCallbackBase(state); err != nil {
		return false, err
	}
	for _, word := range [][2]uint32{{0, 0xae66fc}, {4, 0xae66f0}, {0x1c, 0}, {0x20, 0}} {
		if err := state.frame.storeRaw32(state.offset+int32(word[0]), word[1]); err != nil {
			return false, err
		}
	}
	return true, nil
}
