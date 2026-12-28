//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "saved_player.h"
*/
import "C"
import (
	"errors"
	"fmt"
	"runtime/cgo"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/save"
)

type SavedPlayer struct {
	ID, Team, Cities, Units, Gold, Population, NetID int
	Alive, Human                                     bool
}
type RestoredPlayers struct {
	Bytes, Cities, Units, Population int
	Players                          []SavedPlayer
}

func savedPlayerLayout(p gamecore.Provider) (save.PlayerWireLayout, error) {
	var a C.x5_player_schema
	var e C.x5_failure
	if C.x5_saved_player_schema_v1(p.Handle, p.Base, &a, &e) == 0 {
		return save.PlayerWireLayout{}, errors.New(C.GoString(&e.text[0]))
	}
	control, bombard := p.SavedPlayerExtensions()
	var consumption []int32
	if a.consumption_rows != 0 {
		if a.buildings < 0 {
			return save.PlayerWireLayout{}, errors.New("negative building catalog size")
		}
		consumption = make([]int32, a.buildings)
		if len(consumption) > 0 && C.x5_saved_consumption_rows_v1(p.Handle, p.Base, (*C.int32_t)(&consumption[0]), a.buildings, &e) == 0 {
			return save.PlayerWireLayout{}, errors.New(C.GoString(&e.text[0]))
		}
	}
	return save.PlayerWireLayout{
		SDKExtent:          a.sdk_extent != 0,
		Consumption:        consumption,
		PlayerControlFlags: control, UnitBombardData: bombard,
		Players: int64(a.players), Teams: int64(a.teams), Yields: int64(a.yields),
		Commerce: int64(a.commerce), Domains: int64(a.domains), Feats: int64(a.feats),
		Options: int64(a.options), CityPlots: int64(a.cityplots), UnitAIs: int64(a.unitais),
		Contacts: int64(a.contacts), Memories: int64(a.memories), FreeIndexMask: int(a.freeindexmask),
		XYBytes: int64(a.xybytes), IDBytes: int64(a.idbytes), MissionBytes: int64(a.missionbytes),
		TradeBytes: int64(a.tradebytes), OrderBytes: int64(a.orderbytes), Bonuses: int64(a.bonuses),
		Improvements: int64(a.improvements), Buildings: int64(a.buildings), Features: int64(a.features),
		UnitClasses: int64(a.unitclasses), BuildingClasses: int64(a.buildingclasses), Hurries: int64(a.hurries),
		SpecialBuildings: int64(a.specialbuildings), CivicOptions: int64(a.civicoptions), Religions: int64(a.religions),
		Corps: int64(a.corps), Upkeeps: int64(a.upkeeps), Specialists: int64(a.specialists),
		Techs: int64(a.techs), VoteSources: int64(a.votesources), Projects: int64(a.projects),
		Units: int64(a.units), UnitCombats: int64(a.unitcombats), Promotions: int64(a.promotions),
		Terrains: int64(a.terrains), Emphasizes: int64(a.emphasizes), EventTriggers: int64(a.eventtriggers),
		TradeRoutes: int64(a.traderoutes),
		Fields: save.PlayerFields{
			CheckVersion: a.check_version != 0, MaxVersion: uint32(a.max_version), AIVersion: uint32(a.ai_version),
			UnitVersion: uint32(a.unit_version), CityVersion: uint32(a.city_version),
			PlayerWords: int64(a.player_words), PlayerFlags: int64(a.player_flags), Descriptions: int64(a.descriptions),
			BirthWords: int64(a.birth_words), PlayerEnums: int64(a.player_enums), ModifierWords: int64(a.modifier_words),
			CatalogWords: int64(a.catalog_words), CatalogFlags: int64(a.catalog_flags),
			ChoiceState: a.choice_state != 0, SpecialistCommerce: a.specialist_commerce != 0,
			BuildingChanges: a.building_changes != 0, PlotNames: a.plot_names != 0,
			InflationVersion: uint32(a.inflation_version), PlayerTail: int64(a.player_tail), CityPlotList: a.city_plot_list != 0,
			RemovedAIWords: int64(a.removed_ai_words), TargetVersion: uint32(a.target_version), IncomeVersion: uint32(a.income_version),
			AttitudeArrays: int64(a.attitude_arrays), CivPlayers: int64(a.civ_players), UnitWeights: a.unit_weights != 0,
			UnitTarget: a.unit_target != 0, ObstacleWord: a.obstacle_word != 0, UnitFeatureArrays: int64(a.unit_feature_arrays),
			SeparateHistory: a.separate_history != 0, AIWords: int64(a.ai_words), AITail: int64(a.ai_tail),
			UnitWords: int64(a.unit_words), CityWords: int64(a.city_words), CityFlags: int64(a.city_flags),
			CityEnums: int64(a.city_enums), CityModifiers: int64(a.city_modifiers),
			CityCultures: int64(a.city_cultures), CityOwners: int64(a.city_owners), CityPlotWords: int64(a.city_plot_words),
			CityImprovements: int64(a.city_improvements), CityUnitFlags: int64(a.city_unit_flags),
			CityBonusYields: int64(a.city_bonus_yields), CityChanges: int64(a.city_changes),
			CityBuildings: int64(a.city_buildings), ConverterList: a.converter_list != 0,
			CityCatalogWords: int64(a.city_catalog_words), MetricHistory: a.metric_history != 0, Metrics: int64(a.metrics),
			CityEffects: a.city_effects != 0, CityTail: int64(a.city_tail), CityAIVersion: uint32(a.city_ai_version),
			EmphasizeWords: int64(a.emphasize_words), ConstructionValues: a.construction_values != 0,
		},
	}, nil
}

func RestoreSavedPlayers(p gamecore.Provider) (RestoredPlayers, error) {
	return RestoreSavedPlayerRecords(p, nil)
}

func RestoreSavedPlayerRecords(p gamecore.Provider, visit save.PlayerRecordVisitor) (result RestoredPlayers, err error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return result, err
	}
	if h.cold == nil || h.cold.teamBytes == 0 || h.cold.playerBytes != 0 {
		return result, errors.New("saved players require freshly restored teams")
	}
	l, err := savedPlayerLayout(p)
	if err != nil {
		return result, err
	}
	tail := h.cold.envelope.World[h.cold.gameBytes+h.cold.mapBytes+h.cold.teamBytes:]
	spans := make([][]byte, l.Players)
	for i := range spans {
		if l.SDKExtent && visit == nil {
			break
		}
		n, e := save.WalkPlayerExtent(tail, i, l, visit)
		if e != nil {
			return result, e
		}
		spans[i], tail = tail[:n:n], tail[n:]
	}
	for i, raw := range spans {
		if l.SDKExtent {
			raw = tail
		}
		in := &initInput{reader: save.NewReader(raw)}
		token := cgo.NewHandle(in)
		var row C.x5_loaded_player
		var e C.x5_failure
		ok := C.x5_read_saved_player_v1(p.Handle, p.Base, C.int32_t(i), C.uintptr_t(token), &row, &e)
		token.Delete()
		switch {
		case in.err != nil:
			err = in.err
		case ok == 0:
			err = errors.New(C.GoString(&e.text[0]))
		case l.SDKExtent:
			raw, tail = tail[:len(tail)-in.reader.Left()], tail[len(tail)-in.reader.Left():]
			err = Check(p)
		case in.reader.Left() != 0:
			err = fmt.Errorf("saved player %d native boundary differs by %d bytes", i, in.reader.Left())
		default:
			err = Check(p)
		}
		if err != nil {
			h.fail(err)
			return RestoredPlayers{}, err
		}
		v := SavedPlayer{ID: i, Team: int(row.team), Cities: int(row.cities), Units: int(row.units), Gold: int(row.gold), Population: int(row.population), NetID: int(row.network), Alive: row.alive != 0, Human: row.human != 0}
		result.Players = append(result.Players, v)
		result.Cities += v.Cities
		result.Units += v.Units
		result.Population += v.Population
		result.Bytes += len(raw)
	}
	h.cold.playerBytes = result.Bytes
	return result, nil
}
