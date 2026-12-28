package audio

import "errors"

type Voice2DState struct {
	Handle        int32
	ScriptOrdinal int32
	ScriptID      string
	Playing       bool
	Paused        bool
}

type observed2D struct {
	state Voice2DState
	err   error
}

func (o *Output) Observe2D(handle int32) (Voice2DState, error) {
	if handle == 0 {
		return Voice2DState{}, nil
	}
	if handle < 0 {
		return Voice2DState{}, errors.New("2D observation outside the positive owner ID domain")
	}
	if !o.Ready() {
		return Voice2DState{}, ErrOutputClosed
	}
	req := &VoiceRequest{observation: make(chan observed2D), disconnected: o.done}
	if !o.Submit(Command{Kind: Observe2DVoice, Handle: handle, Voice: req}) {
		return Voice2DState{}, ErrOutputClosed
	}
	select {
	case result := <-req.observation:
		return result.state, result.err
	case <-o.done:
		return Voice2DState{}, ErrOutputClosed
	}
}

func (v *VoiceRequest) complete2D(state Voice2DState, err error) bool {
	if !v.completed.CompareAndSwap(false, true) {
		return false
	}
	select {
	case <-v.disconnected:
		return false
	default:
	}
	select {
	case v.observation <- observed2D{state, err}:
		return true
	case <-v.disconnected:
		return false
	}
}
