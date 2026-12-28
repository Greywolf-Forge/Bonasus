package save

import (
	"fmt"
	"math"
)

type PlayerWireLayout struct {
	SDKExtent bool

	Consumption                                                                                                                                                                                                                                                               []int32
	Fields                                                                                                                                                                                                                                                                    PlayerFields
	PlayerControlFlags, UnitBombardData                                                                                                                                                                                                                                       bool
	Players, Teams, Yields, Commerce, Domains, Feats, Options, CityPlots, UnitAIs, Contacts, Memories                                                                                                                                                                         int64
	Bonuses, Improvements, Buildings, Features, UnitClasses, BuildingClasses, Hurries, SpecialBuildings, CivicOptions, Religions, Corps, Upkeeps, Specialists, Techs, VoteSources, Projects, Units, UnitCombats, Promotions, Terrains, Emphasizes, EventTriggers, TradeRoutes int64
	XYBytes, IDBytes, MissionBytes, TradeBytes, OrderBytes                                                                                                                                                                                                                    int64
	FreeIndexMask                                                                                                                                                                                                                                                             int
}

type PlayerFields struct {
	ChoiceState, SpecialistCommerce, BuildingChanges, PlotNames, CityPlotList    bool
	InflationVersion, TargetVersion, IncomeVersion, CityAIVersion                uint32
	PlayerTail, RemovedAIWords, AttitudeArrays, CivPlayers, UnitFeatureArrays    int64
	UnitWeights, UnitTarget, ObstacleWord                                        bool
	CityBuildings, CityCatalogWords, Metrics, CityTail, EmphasizeWords           int64
	ConverterList, MetricHistory, CityEffects, ConstructionValues                bool
	CheckVersion                                                                 bool
	MaxVersion, AIVersion, UnitVersion, CityVersion                              uint32
	PlayerWords, PlayerFlags, Descriptions, BirthWords, PlayerEnums              int64
	ModifierWords, CatalogWords, CatalogFlags                                    int64
	SeparateHistory                                                              bool
	AIWords, AITail, UnitWords                                                   int64
	CityWords, CityFlags, CityEnums, CityModifiers, CityCultures, CityOwners     int64
	CityPlotWords, CityImprovements, CityUnitFlags, CityBonusYields, CityChanges int64
}

func (w *gameWire) words(n int64)         { w.take(4 * n) }
func (w *gameWire) listBytes(width int64) { w.take(int64(w.count()) * width) }
func (w *gameWire) owner(slot int) {
	if id := w.word(); int(id) != slot {
		w.fail(fmt.Sprintf("SDK slot %d has foreign saved owner %d", slot, id))
	}
}
func (w *gameWire) event() int32 {
	id := w.word()
	w.words(12)
	w.text(true)
	w.text(true)
	return id
}
func (w *gameWire) unit(slot int, l PlayerWireLayout) int32 {
	flag := uint32(w.word())
	if l.Fields.CheckVersion && flag > l.Fields.UnitVersion {
		w.fail("unsupported SDK CvUnit flags")
	}
	if l.UnitBombardData {
		w.words(2)
	}
	id := w.word()
	w.words(56 + l.Fields.UnitWords)
	if flag < 2 {
		w.word()
	}
	if l.Fields.UnitTarget {
		w.word()
		w.bools(2)
		w.reference(l.Players)
		w.index(l.Techs, true, "unit discovery technology")
	}
	w.bools(6)
	if flag > 0 {
		w.bools(1)
	}
	if l.Fields.ObstacleWord {
		if obstacle := w.word(); obstacle != 0 && obstacle != 1 {
			w.fail("invalid unit obstacle flag")
		}
	}
	w.owner(slot)
	w.word()
	kind := w.word()
	if kind < 0 || int64(kind) >= l.Units {
		w.fail("saved unit type outside active SDK UnitInfo catalog")
	}
	w.words(5 + l.Domains)
	w.text(true)
	w.text(false)
	w.bools(l.Promotions)
	w.words(3*l.Terrains + (3+l.Fields.UnitFeatureArrays)*l.Features + l.UnitCombats)
	w.words(4)
	return id
}
func (w *gameWire) city(slot int, l PlayerWireLayout, visit PlayerRecordVisitor) int32 {
	f := l.Fields
	if flag := uint32(w.word()); f.CheckVersion && flag > f.CityVersion {
		w.fail("unsupported SDK CvCity flags")
	}
	id := w.word()
	w.words(86 + f.CityWords)
	w.bools(9 + f.CityFlags)
	w.owner(slot)
	w.words(3 + f.CityEnums)
	w.words(9*l.Yields + 8*l.Commerce + 2*l.Domains + f.CityModifiers)
	cultures, owners := f.CityCultures, f.CityOwners
	if cultures == 0 {
		cultures = l.Players
	}
	w.words(cultures + l.Players)
	if owners == 0 {
		owners = l.Players
	} else {
		w.words(owners)
	}
	w.bools(owners + l.Players + 2*l.Teams)
	w.words(f.CityPlotWords)
	w.text(true)
	w.text(false)
	w.words(4*l.Bonuses + l.Projects + 6*l.Buildings + 4*l.Units + 4*l.Specialists + l.Improvements + 2*l.Religions + l.UnitCombats + l.Promotions)
	w.words(f.CityImprovements*l.Improvements + f.CityBuildings*l.Buildings)
	if f.ConverterList {
		for n := w.count(); n > 0 && w.err == nil; n-- {
			w.index(l.Buildings, false, "city converter building")
		}
	}
	w.bools(l.CityPlots + l.Religions + l.Corps + f.CityUnitFlags*l.Units)
	w.words(f.CityBonusYields * l.Bonuses * l.Yields)
	w.words(f.CityCatalogWords)
	w.words(2 * l.TradeRoutes)
	w.listBytes(l.OrderBytes)
	w.word()
	w.bools(1)
	for _, n := range []int64{l.Yields, l.Yields, l.Commerce} {
		w.words(n)
		w.bools(n)
	}
	if f.MetricHistory {
		w.words(f.Metrics)
		w.turnValues(f.Metrics)
	}
	w.listBytes(4)
	if f.CityEffects {
		w.modifiers(l.Specialists, l.Yields)
		w.modifiers(l.Specialists, l.Commerce)
		w.modifiers(l.Improvements, l.Yields)
	}
	for _, size := range []int64{12, 12, 8, 8} {
		w.listBytes(size)
	}
	for i := int64(0); i < f.CityChanges && w.err == nil; i++ {
		for n := w.count(); n > 0 && w.err == nil; n-- {
			if kind := w.word(); kind < 0 || int64(kind) >= l.BuildingClasses {
				w.fail("saved city modifier outside SDK building classes")
			}
			w.word()
		}
	}
	w.words(f.CityTail)
	version := uint32(w.word())
	if f.CheckVersion && version > f.CityAIVersion {
		w.fail("unsupported SDK CvCityAI flags")
	}
	w.words(2 + f.EmphasizeWords)
	w.bools(2)
	w.words(2 + l.Yields + l.Commerce)
	w.bools(1)
	w.words(2 * l.CityPlots)
	w.bools(l.Emphasizes)
	w.words(l.Yields + 2)
	closeness := w.take(4 * l.Players)
	if visit != nil && w.err == nil {
		visit(slot, "city player closeness", id, closeness)
	}
	w.words(4)
	if f.ConstructionValues {
		w.words(2 + l.BuildingClasses)
		if version >= 2 {
			w.word()
		}
	}
	return id
}
func (w *gameWire) group(slot int, l PlayerWireLayout) int32 {
	w.word()
	id := w.word()
	w.word()
	w.bools(1)
	w.owner(slot)
	w.words(2)
	w.listBytes(l.IDBytes)
	w.listBytes(l.MissionBytes)
	w.words(3)
	w.bools(1)
	w.words(3)
	w.bools(1)
	w.words(2)
	return id
}
func (w *gameWire) message() {
	w.text(true)
	w.text(false)
	w.text(false)
	w.words(4)
	w.bools(2)
	w.words(4)
	w.bools(1)
}
func (w *gameWire) popup() {
	w.words(4)
	w.bools(2)
	w.word()
	w.text(true)
	w.text(false)
	w.text(false)
	w.text(false)
	for n := w.count(); n > 0 && w.err == nil; n-- {
		w.text(true)
		w.text(false)
	}
}
func (w *gameWire) diplomacy(l PlayerWireLayout) {
	w.words(3)
	w.listBytes(l.TradeBytes)
	w.listBytes(l.TradeBytes)
	w.bools(2)
	w.word()
	w.bools(3)
	w.text(true)

	for n := w.count(); n > 0 && w.err == nil; n-- {
		switch kind := w.word(); {
		case kind == 9:
			w.text(false)
		case kind == 10:
			w.text(true)
		case kind >= 0 && kind <= 8:
			w.take(8)
		default:
			w.fail("unknown saved FVariable type")
		}
	}
}

func PlayerExtent(data []byte, slot int, l PlayerWireLayout) (int, error) {
	return WalkPlayerExtent(data, slot, l, nil)
}

type PlayerRecordVisitor func(slot int, kind string, id int32, raw []byte)

func WalkPlayerExtent(data []byte, slot int, l PlayerWireLayout, visit PlayerRecordVisitor) (int, error) {
	if l.SDKExtent {
		if visit != nil {
			return 0, fmt.Errorf("player %d has no detached reader for this SDK", slot)
		}
		return len(data), nil
	}
	if slot < 0 || int64(slot) >= l.Players || l.Teams <= 0 || l.Units <= 0 || l.FreeIndexMask < 0 || l.TradeRoutes < 0 {
		return 0, fmt.Errorf("invalid SDK player dimensions/slot %d", slot)
	}
	f := l.Fields
	for _, n := range []int64{
		f.PlayerTail, f.RemovedAIWords, f.AttitudeArrays, f.CivPlayers, f.UnitFeatureArrays,
		f.CityBuildings, f.CityCatalogWords, f.Metrics, f.CityTail, f.EmphasizeWords,
		f.PlayerWords, f.PlayerFlags, f.Descriptions, f.BirthWords, f.PlayerEnums,
		f.ModifierWords, f.CatalogWords, f.CatalogFlags, f.AIWords, f.AITail, f.UnitWords,
		f.CityWords, f.CityFlags, f.CityEnums, f.CityModifiers, f.CityCultures, f.CityOwners,
		f.CityPlotWords, f.CityImprovements, f.CityUnitFlags, f.CityBonusYields, f.CityChanges,
	} {
		if n < 0 || n > math.MaxInt32 {
			return 0, fmt.Errorf("invalid SDK player field size %d", n)
		}
	}
	if f.CivPlayers > l.Players || f.RemovedAIWords > 10 || f.TargetVersion > f.AIVersion ||
		f.IncomeVersion > f.AIVersion || f.InflationVersion > f.MaxVersion ||
		l.Consumption != nil && int64(len(l.Consumption)) != l.Buildings {
		return 0, fmt.Errorf("inconsistent SDK player fields for slot %d", slot)
	}
	w := gameWire{r: NewReader(data)}
	flag := uint32(w.word())
	if f.CheckVersion && flag > f.MaxVersion {
		return 0, fmt.Errorf("unsupported SDK CvPlayer flags %d", flag)
	}
	if l.PlayerControlFlags {
		w.bools(2)
	}
	w.words(92 + f.PlayerWords)
	w.bools(9 + f.PlayerFlags)
	for i := int64(0); i < f.Descriptions && w.err == nil; i++ {
		w.text(true)
	}
	w.words(f.BirthWords)
	if f.ChoiceState {
		w.bools(1)
		w.count()
	}
	w.owner(slot)
	w.words(4 + f.PlayerEnums)
	w.words(5*l.Yields + 8*l.Commerce + l.Players + l.Teams + f.ModifierWords)
	w.bools(l.Feats + l.Options)
	w.text(false)
	w.words(2*l.Bonuses + l.Improvements + 3*l.Buildings + l.Features + 2*l.UnitClasses + 2*l.BuildingClasses + l.Hurries + l.SpecialBuildings + 2*l.CivicOptions + l.Religions + l.Corps + l.Upkeeps + l.Specialists)
	w.words(f.CatalogWords)
	w.bools(l.Techs + l.VoteSources + f.CatalogFlags)
	w.words(l.CivicOptions + (l.Specialists+l.Improvements)*l.Yields)
	if f.SpecialistCommerce {
		w.words(l.Specialists * l.Commerce)
	}
	if f.BuildingChanges {
		w.modifiers(l.BuildingClasses, l.Yields)
		w.modifiers(l.BuildingClasses, l.Commerce)
	}
	w.listBytes(4)
	w.listBytes(4)
	w.countedText()
	if f.PlotNames {
		w.plotNames()
	}
	records := []struct {
		name string
		read func() int32
	}{
		{"plot groups", func() int32 {
			w.word()
			id := w.word()
			w.owner(slot)
			w.words(l.Bonuses)
			if l.Consumption != nil {
				w.consumptionRows(l.Consumption)
			}
			w.listBytes(l.XYBytes)
			if f.CityPlotList {
				w.listBytes(l.XYBytes)
			}
			return id
		}},
		{"cities", func() int32 { return w.city(slot, l, visit) }}, {"units", func() int32 { return w.unit(slot, l) }},
		{"selection groups", func() int32 { return w.group(slot, l) }}, {"triggered events", w.event},
	}
	for _, part := range records {
		if w.err == nil {
			read := part.read
			if visit != nil {
				read = func() int32 {
					start := len(data) - w.r.Left()
					id := part.read()
					if w.err == nil {
						visit(slot, part.name, id, data[start:len(data)-w.r.Left()])
					}
					return id
				}
			}
			w.slotRecords(l.FreeIndexMask, read)
		}
		if w.err != nil {
			return 0, fmt.Errorf("player %d %s at byte %d: %w", slot, part.name, len(data)-w.r.Left(), w.err)
		}
	}
	for _, read := range []func(){w.message, w.popup, func() { w.diplomacy(l) }} {
		for n := w.count(); n > 0 && w.err == nil; n-- {
			read()
		}
	}
	if !f.SeparateHistory {

		for i := 0; i < 7 && w.err == nil; i++ {
			w.listBytes(8)
		}
	}
	for i := 0; i < 2; i++ {
		for n := w.count(); n > 0 && w.err == nil; n-- {
			w.word()
			w.event()
		}
	}
	for i := 0; i < 4; i++ {
		w.listBytes(8)
	}
	if flag > 0 {
		w.listBytes(4)
	} else {
		w.bools(min(int64(176), l.EventTriggers))
	}
	w.words(2)
	if f.InflationVersion != 0 && flag >= f.InflationVersion {
		w.word()
	}
	w.words(f.PlayerTail)
	version := uint32(w.word())
	if f.CheckVersion && (version > f.AIVersion || f.TargetVersion == 0 && version != f.AIVersion) {
		w.fail("unsupported SDK CvPlayerAI flags")
	}
	for _, since := range [...]uint32{f.TargetVersion, f.IncomeVersion} {
		if since > 0 && version >= since {
			w.word()
		}
	}
	w.words(10 + f.AIWords - f.RemovedAIWords + l.Yields + 2*l.Commerce + 3 + 2*l.UnitAIs + (8+f.AttitudeArrays)*l.Players)
	if f.CivPlayers > 0 {
		if version >= 13 {
			w.bools(f.CivPlayers)
		}
		if version >= 14 {
			w.bools(f.CivPlayers)
		}
		w.words(l.Players)
	}
	w.bools(l.Players)
	w.words(l.Players * (l.Contacts + l.Memories))
	w.bools(1)
	w.word()
	w.listBytes(4)
	w.words(l.Bonuses + l.UnitClasses + l.UnitCombats)
	if f.UnitWeights {
		w.weights(l.UnitClasses)
	}
	w.words(l.Players + f.AITail)
	if w.err != nil {
		return 0, fmt.Errorf("player %d suffix at byte %d: %w", slot, len(data)-w.r.Left(), w.err)
	}
	return len(data) - w.r.Left(), nil
}
