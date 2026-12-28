//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "audio.h"
*/
import "C"

import (
	"bonasusx5/internal/platform"
	"errors"
	"runtime/cgo"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/gamecore"
)

type audioService struct {
	soundEnabled     *bool
	worldAudio       worldAudioState
	soundtrack       soundtrackState
	tags             audio.Catalog
	speakers         *audio.SpeakerConfigs
	speakerErr       error
	speakerSelection *SpeakerSelection

	unitSounds     *unitSoundObservation
	output         *audio.Output
	soundActivity  SoundActivity
	selectionReady *bool
}

func SetSoundSelectionReady(p gamecore.Provider, ready bool) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	h.selectionReady = &ready
	if !ready && !h.soundtrack.main {
		h.fadeSoundtrack(0)
	}
	if h.output.Ready() {
		h.output.Submit(audio.Command{Kind: audio.SelectionReady, Ready: ready})
	}
	return nil
}

func loadAudio3D(host *services) error  { return host.loadAudio(audio.ThreeD) }
func loadAudioIDs(host *services) error { return host.loadAudio(audio.TwoD, audio.Soundscape) }
func (s *services) loadAudio(categories ...audio.Category) error {
	sources, err := s.tags.Load(s.catalog, s.codePage, categories...)
	if err != nil {
		return err
	}
	s.sources = append(s.sources, sources...)
	return nil
}

//export x5_audio_disabled
func x5_audio_disabled(token C.uintptr_t) C.int {
	s := cgo.Handle(token).Value().(*services)
	if platform.ThreadID() != s.tid || !s.opened || s.closed {
		s.fail(errors.New("audio status outside active SDK session"))
		return 1
	}
	return truth(!s.output.Ready())
}

//export x5_audio_tag
func x5_audio_tag(token C.uintptr_t, name *C.char, category C.int32_t) C.int32_t {
	s := cgo.Handle(token).Value().(*services)
	if platform.ThreadID() != s.tid || !s.opened || s.closed || name == nil {
		s.fail(errors.New("invalid SDK audio tag request"))
		return -1
	}
	key, err := s.codePage.Decode([]byte(C.GoString(name)))
	if err != nil {
		s.fail(err)
		return -1
	}
	row, err := s.tags.Lookup(audio.Category(category), key)

	if err != nil && !errors.Is(err, audio.ErrFamilyNotLoaded) {
		s.fail(err)
	}
	return C.int32_t(row)
}
