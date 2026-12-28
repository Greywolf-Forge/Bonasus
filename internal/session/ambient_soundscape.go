//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "ambience.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/gamecore"
)

type soundscapeSelection struct {
	generation        uint64
	candidate, active audio.Play
	millis            uint32
}

func (s *soundscapeSelection) observe(generation uint64, p audio.Play, seconds float32) (audio.Play, error) {
	ms := float64(seconds) * 1000
	if !(ms >= 0 && ms <= math.MaxInt32) {
		return audio.Play{}, errors.New("invalid soundscape frame interval")
	}
	if p != (audio.Play{}) && (p.Category != audio.Soundscape || p.Ordinal < 0 || p.ScriptID == "") {
		return audio.Play{}, fmt.Errorf("invalid ambient soundscape %+v", p)
	}
	if s.generation != generation {
		*s = soundscapeSelection{generation: generation}
	}
	if p.ScriptID == "" {
		s.millis = 0
		return s.active, nil
	}
	if p == s.candidate {
		s.millis = min(501, s.millis+uint32(ms))
	} else {
		s.candidate, s.millis = p, 0
	}
	if s.active.ScriptID == "" || s.millis > 500 && s.active != p {
		s.active, s.millis = p, 0
	}
	return s.active, nil
}

func (h *services) soundscapePlay(p gamecore.Provider, id C.int) (audio.Play, error) {
	if err := Check(p); err != nil {
		return audio.Play{}, err
	}
	if id == -1 {
		return audio.Play{}, nil
	}
	play, ok, err := h.tags.NumberedPlay(3, int32(id), [3]float32{})
	if err == nil && !ok {
		err = fmt.Errorf("SDK soundscape %d outside the active catalog", int(id))
	}
	return play, err
}

func (a *WorldAmbience) plotSoundscape(h *services, p gamecore.Provider, focus [3]float32, generation uint64, delta float32) (audio.Play, error) {
	var id C.int
	var f C.x5_failure
	if C.x5_ambient_plot_soundscape(p.Handle, p.Base, C.float(focus[0]), C.float(focus[1]), &id, &f) == 0 {
		return audio.Play{}, errors.New(C.GoString(&f.text[0]))
	}
	scene, err := h.soundscapePlay(p, id)
	if err != nil {
		return audio.Play{}, err
	}
	return a.selection.observe(generation, scene, delta)
}
