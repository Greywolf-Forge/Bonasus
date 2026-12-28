//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "replay.h"
#include <stdlib.h>
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"errors"
	"io"
	"math"
	"runtime/cgo"
	"strings"
	"unsafe"
)

type ReplayIdentity struct {
	Player, Turn int
	Name         string
}
type ReplaySummary struct{ Width, Height, First, Last, Players, Active int }

func WithReplayWriter(p gamecore.Provider, save func(ReplayIdentity) error, run func() error) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if h.replayWriter != nil || save == nil || run == nil {
		return errors.New("invalid or already bound replay service")
	}
	h.replayWriter = save
	defer func() { h.replayWriter = nil }()
	return run()
}

//export x5_engine_replay
func x5_engine_replay(token C.uintptr_t, requested C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	p := activeClient.Load().provider
	id, err := playerTurnIdentity(p, int(requested))
	if err != nil {
		h.fail(err)
		return 0
	}
	if id.Player == -1 {
		return 1
	}
	if h.replayWriter == nil || h.writingReplay {
		h.fail(errors.New("no active replay service or recursive SaveReplay"))
		return 0
	}
	h.writingReplay = true
	defer func() { h.writingReplay = false }()
	if err := h.replayWriter(id); err != nil {
		h.fail(err)
		return 0
	}
	return 1
}

func playerTurnIdentity(p gamecore.Provider, requested int) (ReplayIdentity, error) {
	var player, turn C.int
	var text *C.x5_wide
	var n C.size_t
	var f C.x5_failure
	if C.x5_replay_identity(p.Handle, p.Base, C.int(requested), &player, &turn, &text, &n, &f) == 0 {
		return ReplayIdentity{}, errors.New(C.GoString(&f.text[0]))
	}
	defer C.free(unsafe.Pointer(text))
	id := ReplayIdentity{Player: int(player), Turn: int(turn)}
	if id.Player == -1 {
		return id, nil
	}
	if text == nil || uint64(n) > math.MaxInt {
		return id, errors.New("invalid SDK player name")
	}
	var err error
	id.Name, err = wideText(text, n)
	return id, err
}

func SuggestedSaveName(p gamecore.Provider) (string, error) {
	if _, err := postMenuOwner(p); err != nil {
		return "", err
	}
	id, err := playerTurnIdentity(p, -1)
	if err != nil {
		return "", err
	}
	if id.Player < 0 {
		return "", errors.New("save chooser has no active player")
	}
	date, err := SaveDate(p, int32(id.Turn))
	if err != nil {
		return "", err
	}
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`?*<>|"`, r) {
			return -1
		}
		return r
	}, id.Name+" "+date), nil
}

func WriteReplay(p gamecore.Provider, id ReplayIdentity, blocks []byte, w io.Writer) (ReplaySummary, error) {
	if e := Check(p); e != nil {
		return ReplaySummary{}, e
	}
	v := activeClient.Load()
	if !v.host.writingReplay || w == nil || len(blocks) == 0 {
		return ReplaySummary{}, errors.New("replay output requires the live writer and its completed BC1 image")
	}
	sink := &saveOutput{w: w}
	handle := cgo.NewHandle(sink)
	defer handle.Delete()
	var f C.x5_failure
	var o C.x5_replay_summary
	ok := C.x5_write_replay(p.Handle, p.Base, C.uintptr_t(v.token), C.uintptr_t(handle), C.int(id.Player), (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(blocks))), C.size_t(len(blocks)), &o, &f)
	if sink.err != nil {
		return ReplaySummary{}, sink.err
	}
	if e := Check(p); e != nil {
		return ReplaySummary{}, e
	}
	if ok == 0 {
		return ReplaySummary{}, errors.New(C.GoString(&f.text[0]))
	}
	return replaySummary(o), nil
}
func replaySummary(o C.x5_replay_summary) ReplaySummary {
	return ReplaySummary{int(o.width), int(o.height), int(o.first), int(o.last), int(o.players), int(o.active)}
}
