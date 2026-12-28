//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "audio.h"
*/
import "C"

import (
	"bonasusx5/internal/audio"
	"bonasusx5/internal/gamecore"
	"errors"
)

type SoundActivity struct {
	Calls, Disabled, Submitted uint64
	Speaker                    *SpeakerSelection `json:",omitempty"`
}

func WithSoundOutput(p gamecore.Provider, out *audio.Output, run func() error) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if !out.Ready() || out.Commands == nil || run == nil || h.output != nil {
		return errors.New("invalid or already attached audio output")
	}
	if h.catalog != nil && !h.catalog.AudioEnabled() {
		return run()
	}
	h.output = out
	defer func() { h.output = nil }()

	if h.worldAudio.disabled {
		if err := out.SetWorldLayersEnabled(false); err != nil {
			return err
		}
	}
	if h.selectionReady != nil && out.Ready() {
		out.Submit(audio.Command{Kind: audio.SelectionReady, Ready: *h.selectionReady})
	}
	return run()
}

//export x5_play_general
func x5_play_general(token C.uintptr_t, named C.int, name *C.char, id, kind C.int32_t, x, y, z C.float) {
	h := mapOwner(token)
	if h == nil {
		return
	}
	if !h.beginGeneralSound() {
		return
	}
	pos := [3]float32{float32(x), float32(y), float32(z)}
	var v audio.Play
	var ok bool
	var err error
	if named != 0 {
		raw := C.GoString(name)
		if audio.ScriptCategory(raw) == audio.Infer {
			return
		}
		var key string
		key, err = h.codePage.Decode([]byte(raw))
		if err == nil {
			v, ok, err = h.tags.NamedPlay(key, pos)
		}
	} else {
		v, ok, err = h.tags.NumberedPlay(int32(kind), int32(id), pos)
	}
	if err = h.submitGeneralSound(v, ok, err); err != nil {
		h.fail(err)
	}
}

func (h *services) beginGeneralSound() bool {
	h.soundActivity.Calls++

	if !h.output.Ready() {
		h.soundActivity.Disabled++
		return false
	}
	return true
}

func (h *services) submitGeneralSound(v audio.Play, ok bool, err error) error {
	if err != nil || !ok {
		return err
	}
	if h.output.Submit(audio.Command{Kind: audio.PlayScript, Play: v}) {
		h.soundActivity.Submitted++
	} else {
		h.soundActivity.Disabled++
	}
	return nil
}

func PlayScreenSound(p gamecore.Provider, name string) error {
	if err := Check(p); err != nil {
		return err
	}
	return activeClient.Load().host.playScreenSound(name)
}

func (h *services) playScreenSound(name string) error {
	if name == "" || !h.beginGeneralSound() {
		return nil
	}
	return h.submitGeneralSound(h.tags.NamedPlay(name, [3]float32{-1, -1, -1}))
}

func ReadSoundActivity(p gamecore.Provider) (SoundActivity, error) {
	if err := Check(p); err != nil {
		return SoundActivity{}, err
	}
	h := activeClient.Load().host
	v := h.soundActivity
	if h.speakerSelection != nil {
		selection := *h.speakerSelection
		v.Speaker = &selection
	}
	return v, nil
}

func PlayScriptSound(p gamecore.Provider, category audio.Category, ordinal int32, pos [3]float32) (int32, error) {
	if err := Check(p); err != nil {
		return -1, err
	}
	h := activeClient.Load().host
	if ordinal < 0 || !h.output.Ready() {
		return -1, nil
	}
	var selector int32
	switch category {
	case audio.TwoD:
		selector = 1
	case audio.ThreeD:
		selector = 2
	default:
		return -1, errors.New("invalid CyAudioGame script family")
	}
	v, ok, err := h.tags.NumberedPlay(selector, ordinal, pos)
	if !ok || err != nil {
		return -1, err
	}
	id, err := h.output.StartScript(v)
	if id == 0 || err != nil {
		return -1, err
	}
	return id, nil
}

func StopScreenSound(p gamecore.Provider, id int32) error {
	out, err := SoundOutput(p)
	if err != nil {
		return err
	}
	return out.CloseScreenVoice(id)
}

func SoundOutput(p gamecore.Provider) (*audio.Output, error) {
	if err := Check(p); err != nil {
		return nil, err
	}
	return activeClient.Load().host.output, nil
}
