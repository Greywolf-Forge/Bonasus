//go:build bts319 && x5modules && (linux || (windows && and1091)) && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "and_campaign.h"
#include "saved_game.h"
#include "live_save.h"
#include "setup.h"
#include <stdlib.h>
#ifdef _WIN32
#include <io.h>
#include <fcntl.h>
#include <stdio.h>
#endif


static inline int tagged_binary_io(void) {
#ifdef _WIN32
    if (_setmode(_fileno(stdin), _O_BINARY) < 0 ||
        _setmode(_fileno(stdout), _O_BINARY) < 0) return -1;
#endif
    return 0;
}
int x5_tagged_init_v1(void *,void *,const char *,const char *);
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/save"
)

func ReadTaggedSetup(p gamecore.Provider, assets, cache string) error {
	if !p.UsesTaggedSetup() {
		return errors.New("provider does not support a tagged setup")
	}
	if C.tagged_binary_io() != 0 {
		return errors.New("cannot configure binary tagged setup streams")
	}
	root, dir := C.CString(assets), C.CString(cache)
	defer C.free(unsafe.Pointer(root))
	defer C.free(unsafe.Pointer(dir))
	if C.x5_tagged_init_v1(p.Handle, p.Base, root, dir) != 0 {
		return errors.New("native tagged setup rejected")
	}
	return nil
}

type TaggedIdentity struct {
	Revision, Bytes, Players, Turn, Victories, Options int
	Checksum                                           uint32
	MapScript                                          string
	LockedAssets                                       bool
}

func (expected TaggedIdentity) checkVersion(active, loaded int, current, saved uint32, checksSavedAssets bool) error {
	if active != expected.Revision || loaded != active || saved != expected.Checksum ||
		current != saved && (expected.LockedAssets || !checksSavedAssets) {
		return fmt.Errorf("tagged identity mismatch: active r%d/%08x, loaded r%d/%08x, preflight r%d/%08x", active, current, loaded, saved, expected.Revision, expected.Checksum)
	}
	return nil
}

func RestoreTaggedInit(p gamecore.Provider, e *save.Envelope, expected TaggedIdentity) (ColdInit, error) {
	if e == nil || len(e.InitCore) != expected.Bytes || expected.Players <= 0 || expected.MapScript == "" {
		return ColdInit{}, errors.New("missing isolated tagged InitCore result")
	}
	header, err := save.ReadTaggedInitHeader(e.InitCore)
	if err != nil {
		return ColdInit{}, err
	}
	if !header.IsANDInit() {
		return ColdInit{}, errors.New("unsupported tagged InitCore")
	}
	return restoreSavedInit(p, e, func(info SaveInfo) error {
		if info.MapScript != expected.MapScript || info.Players != expected.Players || info.Turn != expected.Turn || info.Victories != expected.Victories || info.CustomMapOptions != expected.Options {
			return fmt.Errorf("live SDK disagrees with isolated InitCore: %+v", info)
		}
		var actual C.x5_campaign_identity
		var f C.x5_failure
		if C.x5_campaign_identity_v1(p.Handle, p.Base, &actual, &f) == 0 {
			return errors.New(C.GoString(&f.text[0]))
		}
		if err := expected.checkVersion(int(actual.revision), int(actual.saved_revision), uint32(actual.checksum), uint32(actual.saved_checksum), p.ChecksSavedAssets()); err != nil {
			return err
		}
		if actual.checksum != actual.saved_checksum {

			fmt.Fprintf(os.Stderr, "Saved XML %08x differs from active XML %08x. GameCore handles modifier recalculation on load.\n", actual.saved_checksum, actual.checksum)
		}
		return Check(p)
	})
}

func RestoreTaggedWorld(p gamecore.Provider) (result RestoredGame, err error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return result, err
	}
	c := h.cold
	if h.campaignCache == "" || c == nil || h.mapScript == nil || c.gameBytes != 0 {
		return result, errors.New("tagged world requires a fresh campaign InitCore")
	}
	var schema C.x5_write_schema
	var f C.x5_failure
	if C.x5_write_schema_v1(p.Handle, p.Base, &schema, &f) == 0 {
		return result, errors.New(C.GoString(&f.text[0]))
	}
	if schema.players <= 0 || schema.teams <= 0 {
		return result, errors.New("empty SDK slots")
	}
	in := &initInput{reader: save.NewReader(c.envelope.World)}
	handle := cgo.NewHandle(in)
	defer handle.Delete()
	token := C.uintptr_t(handle)
	var game C.x5_loaded_game
	read := func(kind C.int32_t, slots int, consumed *int) error {
		for slot := 0; slot < slots; slot++ {
			before := in.reader.Left()
			var ok C.int
			if kind == C.X5_WRITE_GAME {
				ok = C.x5_read_saved_game_v1(p.Handle, p.Base, token, &game, &f)
			} else {
				ok = C.x5_campaign_read_v1(p.Handle, p.Base, kind, C.int32_t(slot), token, &f)
			}
			var issue error
			switch {
			case in.err != nil:
				issue = in.err
			case ok == 0:
				issue = errors.New(C.GoString(&f.text[0]))
			case in.reader.Left() >= before:
				issue = errors.New("SDK consumed no record")
			default:
				issue = Check(p)
			}
			if issue != nil {
				return fmt.Errorf("SDK record kind=%d slot=%d offset=%d: %w", kind, slot, len(c.envelope.World)-before, issue)
			}
			*consumed += before - in.reader.Left()
		}
		return nil
	}
	if err = read(C.X5_WRITE_GAME, 1, &c.gameBytes); err == nil {
		err = h.signs.begin(activeClient.Load().token)
	}
	if err == nil {
		err = read(C.X5_WRITE_MAP, 1, &c.mapBytes)
	}
	if err == nil {
		err = read(C.X5_WRITE_TEAM, int(schema.teams), &c.teamBytes)
	}
	if err == nil {
		err = read(C.X5_WRITE_PLAYER, int(schema.players), &c.playerBytes)
	}
	if err != nil {
		h.fail(err)
		return result, err
	}
	if _, err = RestoreSavedStatistics(p); err != nil {
		return result, err
	}
	return RestoredGame{Bytes: len(c.envelope.World), Turn: int(game.turn), Elapsed: int(game.elapsed), Cities: int(game.cities), ActivePlayer: int(game.active), MapSeed: uint32(game.map_seed), SyncSeed: uint32(game.sync_seed)}, nil
}

func EnableCampaignOption(p gamecore.Provider, name string) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if h.campaignCache == "" || h.cold == nil || !h.cold.statistics || h.cold.python || name == "" {
		return errors.New("campaign option outside initial setup")
	}
	rows, err := menuInfo(p, C.X5_OPTION)
	if err != nil {
		return err
	}
	for i, row := range rows {
		if row.Type != name {
			continue
		}
		var f C.x5_failure
		var visible C.int32_t
		if C.x5_option_visible_v1(p.Handle, p.Base, C.int32_t(i), &visible, &f) == 0 {
			return errors.New(C.GoString(&f.text[0]))
		}
		if visible == 0 {
			return fmt.Errorf("hidden campaign option %q", name)
		}
		if C.x5_campaign_enable_option_v1(p.Handle, p.Base, C.int32_t(i), &f) == 0 {
			return errors.New(C.GoString(&f.text[0]))
		}
		return Check(p)
	}
	return fmt.Errorf("unrecognized campaign option %q", name)
}
