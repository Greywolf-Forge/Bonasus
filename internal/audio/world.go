package audio

import "errors"

func (o *Output) Set2DPaused(handle int32, paused bool) (bool, error) {
	if handle == 0 {
		return false, nil
	}
	if handle < 0 {
		return false, errors.New("2D pause outside the positive owner ID domain")
	}
	if !o.Ready() {
		return false, ErrOutputClosed
	}
	req := &VoiceRequest{result: make(chan startedVoice), disconnected: o.done}
	if !o.Submit(Command{Kind: Pause2DVoice, Handle: handle, Ready: paused, Voice: req}) {
		return false, ErrOutputClosed
	}
	select {
	case result := <-req.result:
		return result.handle == handle && result.err == nil, result.err
	case <-o.done:
		return false, ErrOutputClosed
	}
}

func (o *Output) SetWorldLayersEnabled(enabled bool) error {
	if !o.Ready() {
		return ErrOutputClosed
	}
	req := &VoiceRequest{result: make(chan startedVoice), disconnected: o.done}
	if !o.Submit(Command{Kind: WorldLayerGate, Ready: enabled, Voice: req}) {
		return ErrOutputClosed
	}
	select {
	case result := <-req.result:
		return result.err
	case <-o.done:
		return ErrOutputClosed
	}
}
