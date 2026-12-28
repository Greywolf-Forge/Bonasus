package save

import (
	"errors"
	"fmt"
)

type TeamWireLayout struct {
	SDKExtent                                                                   bool
	Teams, Commerce, Domains, VoteSources, Victories, Routes, Projects          int
	UnitClasses, BuildingClasses, Buildings, Techs, Terrains                    int
	Improvements, Yields, Bonuses                                               int
	Players, ExtraCounters, ContactArrays, TargetBytes                          int
	MemberList                                                                  bool
	CheckVersion, PlotMemory                                                    bool
	MaxVersion, AIVersion                                                       uint32
	UnitRoles, BuildingArrays, TechArrays, PostTechArrays, YieldMatrices, Plots int
}

func TeamExtent(raw []byte, l TeamWireLayout, slot int) (int, error) {
	if l.SDKExtent {
		return len(raw), nil
	}
	if slot < 0 || slot >= l.Teams || l.Commerce < 1 || l.Domains < 1 || l.Yields < 1 ||
		l.PlotMemory && l.Plots < 1 || min(l.UnitRoles, l.BuildingArrays, l.TechArrays, l.PostTechArrays, l.YieldMatrices) < 0 ||
		l.MemberList && l.Players < 1 || min(l.ExtraCounters, l.ContactArrays, l.TargetBytes) < 0 ||
		min(l.VoteSources, l.Victories, l.Routes, l.Projects, l.UnitClasses, l.BuildingClasses, l.Buildings, l.Techs, l.Terrains, l.Improvements, l.Bonuses) < 0 {
		return 0, errors.New("invalid active SDK team dimensions or slot")
	}
	w := gameWire{r: NewReader(raw)}
	if version := uint32(w.word()); l.CheckVersion && version > l.MaxVersion {
		return 0, fmt.Errorf("unsupported SDK CvTeam flags %d", version)
	}
	w.take(int64(24+l.ExtraCounters) * 4)
	w.bools(2)
	if id := w.word(); w.err == nil && int(id) != slot {
		return 0, fmt.Errorf("saved team %d has slot identity %d", slot, id)
	}
	w.take(4 * int64(6*l.Teams+l.Commerce+l.Domains+l.VoteSources))
	w.bools(int64((7+l.ContactArrays)*l.Teams + l.Victories))
	w.take(4 * int64(l.Routes))
	var artWords int64
	for i := 0; i < l.Projects && w.err == nil; i++ {
		artWords += int64(w.count())
		if artWords > int64(w.r.Left()/4) {
			w.fail("saved project art exceeds remaining team data")
		}
	}
	w.take(4 * int64(l.Projects))
	w.take(4 * artWords)
	w.words(int64(l.Projects + l.UnitRoles + l.UnitClasses + l.BuildingClasses + l.Terrains + l.Victories))
	w.words(int64(1+l.BuildingArrays) * int64(l.Buildings))
	w.words(int64(2+l.TechArrays) * int64(l.Techs))
	w.bools(2 * int64(l.Techs))
	w.words(int64(l.PostTechArrays) * int64(l.Techs))
	w.words(int64(1+l.YieldMatrices) * int64(l.Improvements) * int64(l.Yields))
	for n := w.count(); n > 0 && w.err == nil; n-- {
		if bonus := int(w.word()); bonus < 0 || bonus >= l.Bonuses {
			w.fail("saved team has an unknown revealed bonus")
		}
	}
	if l.MemberList {
		n := w.count()
		if n > l.Players || n > w.r.Left()/4 {
			w.fail("saved team member count exceeds player slots or available data")
		}
		seen := make(map[int32]bool)
		for i := 0; i < n && w.err == nil; i++ {
			id := w.word()
			if id < 0 || int(id) >= l.Players || seen[id] {
				w.fail("invalid or duplicate team member")
			}
			seen[id] = true
		}
	}
	version := uint32(w.word())
	if l.CheckVersion && version > l.AIVersion {
		w.fail("unsupported SDK CvTeamAI flags")
	}
	w.take(4 * 11 * int64(l.Teams))
	if enemy := int(w.word()); enemy < -1 || enemy >= l.Teams {
		w.fail("saved worst enemy outside SDK team slots")
	}
	w.take(int64(l.TargetBytes) * int64(l.Teams))
	if l.PlotMemory && version >= 1 {
		w.words(int64(l.Plots))
	}
	if w.err != nil {
		return 0, fmt.Errorf("saved team %d: %w", slot, w.err)
	}
	return len(raw) - w.r.Left(), nil
}
