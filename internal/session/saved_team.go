//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "saved_team.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime/cgo"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/save"
)

type SavedTeam struct {
	ID, Members, Cities, Population, KnownTechs int
	Alive                                       bool
}
type RestoredTeams struct {
	Bytes, Cities, Population, KnownTechs int
	Teams                                 []SavedTeam
}

func savedTeamLayout(p gamecore.Provider) (save.TeamWireLayout, error) {
	var dims C.x5_team_schema
	var failure C.x5_failure
	if C.x5_saved_team_schema_v1(p.Handle, p.Base, &dims, &failure) == 0 {
		return save.TeamWireLayout{}, errors.New(C.GoString(&failure.text[0]))
	}
	return save.TeamWireLayout{
		SDKExtent: dims.sdk_extent != 0,
		Plots:     int(dims.plots),
		Teams:     int(dims.teams), Commerce: int(dims.commerce), Domains: int(dims.domains),
		VoteSources: int(dims.vote_sources), Victories: int(dims.victories), Routes: int(dims.routes),
		Projects: int(dims.projects), UnitClasses: int(dims.unit_classes), BuildingClasses: int(dims.building_classes),
		Buildings: int(dims.buildings), Techs: int(dims.techs), Terrains: int(dims.terrains),
		Improvements: int(dims.improvements), Yields: int(dims.yields), Bonuses: int(dims.bonuses),
		Players: int(dims.players), ExtraCounters: int(dims.extra_counters), ContactArrays: int(dims.contact_arrays),
		MemberList: dims.member_list != 0, TargetBytes: int(dims.target_bytes),
		CheckVersion: dims.check_version != 0, MaxVersion: uint32(dims.max_version), AIVersion: uint32(dims.ai_version),
		UnitRoles: int(dims.unit_roles), BuildingArrays: int(dims.building_arrays), TechArrays: int(dims.tech_arrays),
		PostTechArrays: int(dims.post_tech_arrays), YieldMatrices: int(dims.yield_matrices), PlotMemory: dims.plot_memory != 0,
	}, nil
}

func RestoreSavedTeams(p gamecore.Provider) (result RestoredTeams, err error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return result, err
	}
	if h.cold == nil || h.cold.mapBytes == 0 || h.cold.teamBytes != 0 {
		return result, errors.New("saved teams require a freshly restored map")
	}
	layout, err := savedTeamLayout(p)
	if err != nil {
		return result, err
	}
	if layout.PlotMemory && layout.Plots != h.cold.mapPlots {
		return result, errors.New("SDK team memory grid disagrees with restored map")
	}
	var failure C.x5_failure
	raw := h.cold.envelope.World[h.cold.gameBytes+h.cold.mapBytes:]
	in := &initInput{}
	token := cgo.NewHandle(in)
	defer token.Delete()
	for i := 0; i < layout.Teams; i++ {
		remaining := raw[result.Bytes:]
		var size int
		size, err = save.TeamExtent(remaining, layout, i)
		if err != nil {
			break
		}
		in.reader = save.NewReader(remaining[:size])
		var row C.x5_loaded_team
		ok := C.x5_read_saved_team_v1(p.Handle, p.Base, C.int32_t(i), C.uintptr_t(token), &row, &failure)
		if in.err != nil {
			err = in.err
			break
		}
		if ok == 0 {
			err = errors.New(C.GoString(&failure.text[0]))
			break
		}
		if left := in.reader.Left(); layout.SDKExtent {
			size -= left
		} else if left != 0 {
			err = fmt.Errorf("SDK team %d read stopped %d bytes before its boundary", i, left)
			break
		}
		result.Bytes += size
		if err = Check(p); err != nil {
			break
		}
		t := SavedTeam{ID: i, Members: int(row.members), Cities: int(row.cities), Population: int(row.population), KnownTechs: int(row.known_techs), Alive: row.alive != 0}
		result.Teams = append(result.Teams, t)
		result.Cities += t.Cities
		result.Population += t.Population
		result.KnownTechs += t.KnownTechs
	}
	if err != nil {
		h.fail(err)
		return RestoredTeams{}, err
	}
	h.cold.teamBytes = result.Bytes
	return result, nil
}
