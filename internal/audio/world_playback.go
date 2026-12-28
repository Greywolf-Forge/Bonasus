//go:build milesaudio && ((pulse && linux) || (windows && bink)) && amd64 && cgo

package audio

import "errors"

func (v *sampleVoice) setPaused(paused bool, wait func(func() (bool, error)) error) error {
	if !v.delay.playing() {
		v.delay.paused = paused
		return nil
	}
	return v.stream.setPaused(paused, wait)
}

func (v *sampleVoice) observe2D(handle int32) (Voice2DState, error) {
	if v.scriptCategory != TwoD || v.movie {
		return Voice2DState{}, errors.New("2D observation reached a different voice family")
	}
	if !v.delay.playing() {
		return Voice2DState{Handle: handle, ScriptOrdinal: v.scriptOrdinal, ScriptID: v.scriptID, Paused: v.delay.paused}, nil
	}
	if err := requireReady(v.stream); err != nil {
		return Voice2DState{}, err
	}
	paused, err := v.stream.paused()
	if err != nil {
		return Voice2DState{}, err
	}
	state := Voice2DState{
		Handle: handle, ScriptOrdinal: v.scriptOrdinal, ScriptID: v.scriptID,
		Paused: paused, Playing: !paused,
	}
	done, err := v.stream.drained()
	if err != nil {
		return Voice2DState{}, err
	}
	if done {
		state.Playing = false
	}
	return state, nil
}
