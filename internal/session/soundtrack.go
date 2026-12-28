//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "soundtrack.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"unsafe"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/gamecore"
)

func (h *services) worldMusicQuery(p gamecore.Provider, op int) (value, packed int32, tag string, err error) {
	var v, n C.int32_t
	var s *C.char
	var f C.x5_failure
	if C.x5_world_music(p.Handle, p.Base, C.int(op), C.int32_t(h.soundtrack.previous), &v, &n, &s, &f) == 0 {
		return 0, 0, "", errors.New(C.GoString(&f.text[0]))
	}
	if s != nil {
		defer C.free(unsafe.Pointer(s))
		tag, err = h.codePage.Decode([]byte(C.GoString(s)))
	}
	return int32(v), int32(n), tag, errors.Join(err, Check(p))
}
func (h *services) startWorldMusic(v audio.Play, found bool, e error) error {
	if e != nil || !found {
		return e
	}
	id, end, e := h.output.StartTracked2D(v)
	if e != nil {
		fmt.Fprintf(os.Stderr, "World soundtrack %q unavailable: %v\n", v.ScriptID, e)
		return nil
	}
	h.soundtrack.current, h.soundtrack.retired = id, end
	if id > 0 {
		fmt.Fprintf(os.Stderr, "World soundtrack started: %s voice=%d\n", v.ScriptID, id)
	}
	return nil
}

func PlayWorldSoundtrack(p gamecore.Provider, ordinal int32) error {
	h, err := postMenuOwner(p)
	if err != nil || !h.output.Ready() || h.soundtrack.muted || h.soundtrack.custom {
		return err
	}
	if ordinal < 0 {
		return nil
	}
	play, found, err := h.tags.NumberedPlay(1, ordinal, [3]float32{})
	if err != nil || !found {
		return err
	}
	h.fadeSoundtrack(0)
	h.soundtrack.countdown = 1
	return h.startWorldMusic(play, true, nil)
}

func AdvanceWorldSoundtrack(p gamecore.Provider) error {
	h, e := postMenuOwner(p)
	if e != nil || !h.plots.live || !h.output.Ready() {
		return e
	}
	state := &h.soundtrack
	if !state.worldStarted {
		state.worldStarted = true
		state.countdown, state.previous = 1, -1
	}
	if state.main || state.muted || state.custom {
		return nil
	}
	state.collectRetired()
	if h.selectionReady != nil && *h.selectionReady && state.current == 0 && state.secondary == 0 {
		if state.countdown < 1 {
			space, _, _, e := h.worldMusicQuery(p, 0)
			if e != nil {
				return e
			}
			state.countdown = space
		} else {
			state.countdown--
			if state.countdown == 0 {
				row, packed, _, e := h.worldMusicQuery(p, 1)
				if e != nil {
					return e
				}
				if row == -1 || packed == state.previous {
					state.countdown = 1
				} else {
					state.previous = packed
					if e = h.startWorldMusic(h.tags.NumberedPlay(1, row, [3]float32{})); e != nil {
						return e
					}
				}
			}
		}
	}
	bit := int32(C.x5_soundtrack_dirty_bit())
	if h.interfaceBits[bit] {
		_, _, name, e := h.worldMusicQuery(p, 2)
		if e != nil {
			return e
		}
		h.setDirty(bit, false)
		state.countdown = 1
		h.fadeSoundtrack(0)
		if name != "" {
			return h.startWorldMusic(h.tags.NamedPlay(name, [3]float32{}))
		}
	}
	return nil
}
