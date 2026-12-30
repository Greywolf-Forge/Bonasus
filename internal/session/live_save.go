//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "live_save.h"
*/
import "C"

import (
	"bytes"
	"errors"
	"fmt"
	"runtime/cgo"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/save"
)

type NativeSave struct {
	Version               uint32
	Init, World, Checksum []byte
}

func BeforeSave(p gamecore.Provider) error {
	h, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	if !h.appInitialized || !worldCanWrite(h) {
		return errors.New("preSave requires a live application and a complete native world")
	}
	var diag C.x5_failure
	if C.x5_presave_v1(p.Handle, p.Base, &diag) == 0 {
		return errors.New(C.GoString(&diag.text[0]))
	}
	return Check(p)
}

func worldCanWrite(h *services) bool {
	return h.mapScript != nil && h.mapScript.finalized || h.cold != nil && h.cold.statistics
}

type savedExtent func([]byte, int) (int, error)

func savedExtentFor(p gamecore.Provider, part C.int32_t) (savedExtent, error) {
	if p.UsesTaggedSetup() {
		return nil, nil
	}
	switch part {
	case C.X5_WRITE_GAME:
		l, err := savedGameLayout(p)
		return func(b []byte, _ int) (int, error) { return save.GameExtent(b, l) }, err
	case C.X5_WRITE_MAP:
		l, err := savedMapLayout(p)
		return func(b []byte, _ int) (int, error) {
			span, err := save.MapExtent(b, l)
			return span.Bytes, err
		}, err
	case C.X5_WRITE_TEAM:
		l, err := savedTeamLayout(p)
		return func(b []byte, id int) (int, error) { return save.TeamExtent(b, l, id) }, err
	case C.X5_WRITE_PLAYER:
		l, err := savedPlayerLayout(p)
		return func(b []byte, id int) (int, error) { return save.PlayerExtent(b, id, l) }, err
	case C.X5_WRITE_STATS:
		return nil, nil
	default:
		return nil, fmt.Errorf("unknown SDK world section %d", part)
	}
}

type NativeSaveWriter struct {
	lastWorldBytes int
}

func (w *NativeSaveWriter) Capture(p gamecore.Provider) (NativeSave, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return NativeSave{}, e
	}
	if !worldCanWrite(h) {
		return NativeSave{}, errors.New("cannot write an incomplete SDK world")
	}
	var info C.x5_write_schema
	var diag C.x5_failure
	if C.x5_write_schema_v1(p.Handle, p.Base, &info, &diag) == 0 {
		return NativeSave{}, errors.New(C.GoString(&diag.text[0]))
	}
	if !save.ValidVersion(uint32(info.version), h.catalog.ModName() != "") || info.players < 1 || info.teams < 1 {
		return NativeSave{}, fmt.Errorf("invalid SDK save schema: version %d, %d players, %d teams", info.version, info.players, info.teams)
	}
	var init, world, checksum bytes.Buffer
	if e = WriteInitCore(p, &init); e != nil {
		return NativeSave{}, e
	}

	world.Grow(w.lastWorldBytes + w.lastWorldBytes/16)
	sink := &saveOutput{w: &world}
	handle := cgo.NewHandle(sink)
	defer handle.Delete()
	write := func(part C.int32_t, id int) error {
		ok := C.x5_live_write_v1(p.Handle, p.Base, part, C.int32_t(id), C.uintptr_t(handle), &diag)
		if sink.err != nil {
			return sink.err
		}
		if ok == 0 {
			return fmt.Errorf("writing SDK save section %d slot %d: %s", part, id, C.GoString(&diag.text[0]))
		}
		return Check(p)
	}
	for _, group := range []struct {
		part  C.int32_t
		count int
		name  string
	}{
		{C.X5_WRITE_GAME, 1, "CvGameAI"}, {C.X5_WRITE_MAP, 1, "CvMap"}, {C.X5_WRITE_TEAM, int(info.teams), "CvTeamAI"},
		{C.X5_WRITE_PLAYER, int(info.players), "CvPlayerAI"}, {C.X5_WRITE_STATS, 1, "statistics"},
	} {
		extent, err := savedExtentFor(p, group.part)
		if err != nil {
			return NativeSave{}, fmt.Errorf("SDK %s schema: %w", group.name, err)
		}
		for id := 0; id < group.count; id++ {
			start := world.Len()
			if e = write(group.part, id); e != nil {
				return NativeSave{}, e
			}
			if extent == nil {
				continue
			}
			record := world.Bytes()[start:]
			n, err := extent(record, id)
			if err != nil {
				return NativeSave{}, fmt.Errorf("written %s slot %d: %w", group.name, id, err)
			}
			if n != len(record) {
				return NativeSave{}, fmt.Errorf("SDK wrote %d bytes for %s slot %d, read schema consumes %d", len(record), group.name, id, n)
			}
		}
	}
	sink.w = &checksum
	if e = write(C.X5_WRITE_CHECKSUM, 0); e != nil {
		return NativeSave{}, e
	}
	w.lastWorldBytes = world.Len()
	return NativeSave{uint32(info.version), init.Bytes(), world.Bytes(), checksum.Bytes()}, nil
}
