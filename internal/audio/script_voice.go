package audio

import (
	"errors"
	"math"
)

func (o *Output) StartScript(play Play) (int32, error) {
	if play.Category != TwoD && play.Category != ThreeD {
		return 0, errors.New("invalid CyAudioGame voice class")
	}
	return o.startVoice(StartScriptVoice, play, 0, nil)
}

func (o *Output) controlScript(cmd Command) (bool, error) {
	if cmd.Handle <= 0 || !o.Ready() {
		return false, nil
	}
	cmd.Voice = &VoiceRequest{result: make(chan startedVoice), disconnected: o.done}
	if !o.Submit(cmd) {
		return false, ErrOutputClosed
	}
	select {
	case response := <-cmd.Voice.result:
		return response.handle != 0, response.err
	case <-o.done:
		return false, ErrOutputClosed
	}
}

func (o *Output) ScriptPlaying(id int32, class Category, ordinal int32) (bool, error) {
	if ordinal < 0 {
		return false, nil
	}
	return o.controlScript(Command{Kind: ObserveScriptVoice, Handle: id, Play: Play{Category: class, Ordinal: ordinal}})
}

func (o *Output) SetScriptVolume(id int32, volume float32) error {
	if math.IsInf(float64(volume), 0) || math.IsNaN(float64(volume)) {
		return errors.New("non-finite sound volume")
	}
	_, err := o.controlScript(Command{Kind: SetScriptVolume, Handle: id, Volume: min(max(volume, 0), 1)})
	return err
}

func (o *Output) SetScriptPosition(id int32, pos [3]float32) error {
	for _, v := range pos {
		if math.IsInf(float64(v), 0) || math.IsNaN(float64(v)) {
			return errors.New("non-finite sound position")
		}
	}
	_, err := o.controlScript(Command{Kind: SetScriptPosition, Handle: id, Play: Play{Position: pos}})
	return err
}

func (o *Output) DestroyScript(id int32) error {
	_, err := o.controlScript(Command{Kind: DestroyScriptVoice, Handle: id})
	return err
}

func (o *Output) AdvanceScripts() {
	if o != nil && o.pendingRemoval.Swap(false) {
		o.Submit(Command{Kind: RetireScriptVoices})
	}
}

func (o *Output) CloseScreenVoice(id int32) error {
	_, err := o.controlScript(Command{Kind: StopScriptVoice, Handle: id})
	return err
}
