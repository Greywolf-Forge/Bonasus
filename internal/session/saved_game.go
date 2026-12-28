//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "saved_game.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime/cgo"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/save"
)

type RestoredGame struct {
	LastReplayText                                                             string
	Bytes, Turn, Elapsed, Cities, ActivePlayer, ReplayMessages, LastReplayTurn int
	MapSeed, SyncSeed                                                          uint32
}

func savedGameLayout(p gamecore.Provider) (save.GameWireLayout, error) {
	var l C.x5_game_schema
	var failure C.x5_failure
	if C.x5_saved_game_schema_v1(p.Handle, p.Base, &l, &failure) == 0 {
		return save.GameWireLayout{}, errors.New(C.GoString(&failure.text[0]))
	}
	layout := save.GameWireLayout{
		SDKExtent: l.sdk_extent != 0,
		Players:   int(l.players), Teams: int(l.teams), Buildings: int(l.buildings), Yields: int(l.yields),
		TradeBytes: int(l.trade_bytes), FreeIndexMask: int(l.free_mask),
		InfoWords:     int64(l.units) + int64(l.unit_classes) + int64(l.building_classes) + int64(l.projects) + int64(l.civics) + int64(l.votes) + int64(l.religions) + int64(l.corps) + 3*int64(l.vote_sources),
		InfoBooleans:  int64(l.special_units) + int64(l.special_buildings) + int64(l.religions),
		InfoPairs:     int64(l.religions) + int64(l.corps),
		Civilizations: int(l.civilizations), Technologies: int(l.techs),
		Fields: save.GameFields{
			CheckVersion: l.check_version != 0, MaxVersion: uint32(l.max_version), AIVersion: uint32(l.ai_version),
			ExtraCounters: int(l.extra_counters), ExtraOptions: int(l.extra_options),
			Periods: int(l.periods), RankArrays: int(l.rank_arrays),
			DiscoveryBytes: int(l.discovery_bytes), HistoryTypes: int(l.history_types),
			ExtraFlags: int(l.extra_flags), CityRefs: int(l.city_refs), TrailingCounters: int(l.trailing_counters),
		},
	}
	if storage, ok := p.SavedInfoStorage(); ok {
		if C.x5_check_saved_info_storage_v1(p.Handle, p.Base, &l, C.size_t(storage.LeaderTraits),
			C.size_t(storage.CivilizationBuildings), C.size_t(storage.CivilizationUnits), &failure) == 0 {
			return save.GameWireLayout{}, errors.New(C.GoString(&failure.text[0]))
		}
		layout.Overrides = &save.GameInfoOverrides{
			Leaders: int(l.leaders), Traits: int(l.traits), Civilizations: int(l.civilizations),
			BuildingClasses: int(l.building_classes), UnitClasses: int(l.unit_classes), Units: int(l.units),
		}
	}
	return layout, nil
}

func RestoreSavedGame(p gamecore.Provider) (result RestoredGame, err error) {
	host, err := postMenuOwner(p)
	if err != nil {
		return result, err
	}
	if host.cold == nil || host.mapScript == nil || host.cold.gameBytes != 0 {
		return result, errors.New("saved Game.read requires a freshly restored active InitCore")
	}
	layout, err := savedGameLayout(p)
	if err != nil {
		return result, err
	}
	world := host.cold.envelope.World
	n, err := save.GameExtent(world, layout)
	if err != nil {
		return result, fmt.Errorf("saved CvGameAI layout: %w", err)
	}
	input := &initInput{reader: save.NewReader(world[:n])}
	token := cgo.NewHandle(input)
	defer token.Delete()
	var out C.x5_loaded_game
	var failure C.x5_failure
	ok := C.x5_read_saved_game_v1(p.Handle, p.Base, C.uintptr_t(token), &out, &failure)
	if input.err != nil {
		err = input.err
	} else if ok == 0 {
		err = errors.New(C.GoString(&failure.text[0]))
	} else if layout.SDKExtent {
		n -= input.reader.Left()
		err = Check(p)
	} else if input.reader.Left() != 0 {
		err = fmt.Errorf("SDK Game.read ended %d bytes before its confirmed extent", input.reader.Left())
	} else {
		err = Check(p)
	}
	if err != nil {
		host.fail(err)
		return result, err
	}
	message, err := wideText(out.last_text, out.last_text_count)
	if err != nil {
		host.fail(err)
		return result, err
	}
	host.cold.gameBytes = n
	return RestoredGame{LastReplayText: message, Bytes: n, Turn: int(out.turn), Elapsed: int(out.elapsed), Cities: int(out.cities), ActivePlayer: int(out.active),
		ReplayMessages: int(out.replays), LastReplayTurn: int(out.last_turn), MapSeed: uint32(out.map_seed), SyncSeed: uint32(out.sync_seed)}, nil
}
