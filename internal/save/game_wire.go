package save

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

type GameWireLayout struct {
	SDKExtent                                                    bool
	Players, Teams, Buildings, Yields, TradeBytes, FreeIndexMask int
	InfoWords, InfoBooleans, InfoPairs                           int64
	Overrides                                                    *GameInfoOverrides
	Civilizations, Technologies                                  int
	Fields                                                       GameFields
}

type GameFields struct {
	CheckVersion                                                                   bool
	MaxVersion, AIVersion                                                          uint32
	ExtraCounters, ExtraOptions, Periods, RankArrays, DiscoveryBytes, HistoryTypes int
	ExtraFlags, CityRefs, TrailingCounters                                         int
}

func (w *gameWire) civilizationHistory(types, civilizations int) {
	for kind := 0; kind < types && w.err == nil; kind++ {
		n := w.count()
		if n > civilizations || n > w.r.Left()/8 {
			w.fail("invalid SDK civilization history count")
			return
		}
		seen := make(map[int32]bool)
		for i := 0; i < n && w.err == nil; i++ {
			id := w.word()
			if id < 0 || int(id) >= civilizations || seen[id] {
				w.fail("invalid or duplicate SDK history civilization")
				return
			}
			seen[id] = true
			entries := w.count()
			if entries > w.r.Left()/8 {
				w.fail("truncated SDK civilization history")
				return
			}

			turns := make(map[int32]bool)
			for j := 0; j < entries && w.err == nil; j++ {
				turn := w.word()
				if turns[turn] {
					w.fail("duplicate SDK civilization history turn")
					return
				}
				turns[turn] = true
				w.word()
			}
		}
	}
}

type GameInfoOverrides struct {
	Leaders, Traits, Civilizations, BuildingClasses, UnitClasses, Units int
}

type gameWire struct {
	r   *Reader
	err error
}

func (w *gameWire) fail(s string) {
	if w.err == nil {
		w.err = errors.New(s)
	}
}
func (w *gameWire) take(n int64) []byte {
	if w.err != nil {
		return nil
	}
	if n < 0 {
		w.fail("negative SDK wire extent")
		return nil
	}
	var b []byte
	b, w.err = w.r.Take(uint64(n))
	return b
}
func (w *gameWire) word() int32 {
	b := w.take(4)
	if b == nil {
		return 0
	}
	return int32(binary.LittleEndian.Uint32(b))
}
func (w *gameWire) count() int {
	v := w.word()
	if v < 0 {
		w.fail("negative SDK record count")
		return 0
	}
	return int(v)
}
func (w *gameWire) bools(n int64) {
	for _, b := range w.take(n) {
		if b > 1 {
			w.fail("invalid SDK boolean")
			break
		}
	}
}
func (w *gameWire) text(wide bool) {
	if w.err != nil {
		return
	}
	if wide {
		_, _, w.err = w.r.Wide()
	} else {
		_, w.err = w.r.StringBytes(false)
	}
}
func (w *gameWire) countedText() {
	for n := w.count(); n > 0 && w.err == nil; n-- {
		w.text(true)
	}
}

type gameList int

const (
	deals gameList = iota
	selections
	votes
)

func (w *gameWire) record(kind gameList, l GameWireLayout) int32 {
	if kind == deals {
		w.word()
	}
	id := w.word()
	switch kind {
	case deals:
		w.take(3 * 4)
		for i := 0; i < 2; i++ {
			w.take(int64(w.count()) * int64(l.TradeBytes))
		}
	case selections:
		w.word()
		for n := w.count(); n > 0 && w.err == nil; n-- {
			w.take(4 * 4)
			w.text(true)
		}
	case votes:
		w.take(5 * 4)
		w.text(true)
	}
	return id
}

func (w *gameWire) freeList(kind gameList, l GameWireLayout) {
	w.slotRecords(l.FreeIndexMask, func() int32 { return w.record(kind, l) })
}

func (w *gameWire) slotRecords(indexMask int, readRecord func() int32) {
	slots := w.count()
	last, head, free := int(w.word()), int(w.word()), w.count()
	w.word()
	if slots > indexMask+1 || slots&(slots-1) != 0 || last < -1 || last >= slots || free > last+1 {
		w.fail("saved SDK free-list header outside its native storage")
		return
	}
	links := w.take(int64(slots) * 4)
	if w.err != nil {
		return
	}
	occupied := make([]bool, last+1)
	for i := 0; i < free; i++ {
		if head < 0 || head > last || occupied[head] {
			w.fail("invalid saved SDK free-list chain")
			return
		}
		occupied[head] = true
		head = int(int32(binary.LittleEndian.Uint32(links[head*4:])))
	}
	if head != -1 {
		w.fail("inconsistent saved SDK free-list tail")
		return
	}
	used := w.count()
	if used != last+1-free {
		w.fail("inconsistent saved SDK occupied slot count")
		return
	}
	for i := 0; i < used && w.err == nil; i++ {
		id := readRecord()
		index := int(uint32(id) & uint32(indexMask))
		if index > last || occupied[index] {
			w.fail("saved SDK record ID does not name an available allocated slot")
			return
		}
		occupied[index] = true
	}
}

func (w *gameWire) infoMatrix(rows, columns, limit int, flags bool) {
	if w.err != nil {
		return
	}
	if rows < 0 || columns < 0 || limit < 0 || rows > 0 && columns > w.r.Left()/4/rows {
		w.fail("saved Info matrix outside the remaining Game stream")
		return
	}
	data := w.take(int64(rows*columns) * 4)
	if flags {
		return
	}
	for len(data) != 0 {
		index := int32(binary.LittleEndian.Uint32(data))
		if index < -1 || int64(index) >= int64(limit) {
			w.fail("saved civilization override is outside the active Info family")
			return
		}
		data = data[4:]
	}
}

func GameExtent(world []byte, l GameWireLayout) (int, error) {
	if l.SDKExtent {
		return len(world), nil
	}
	if l.Players <= 0 || l.Teams <= 0 || l.Buildings < 0 || l.Yields < 0 || l.TradeBytes < 1 ||
		l.FreeIndexMask < 0 || l.FreeIndexMask >= math.MaxInt32 || l.InfoWords < 0 || l.InfoBooleans < 0 || l.InfoPairs < 0 {
		return 0, errors.New("invalid SDK Game wire layout")
	}
	w := gameWire{r: NewReader(world)}
	version := uint32(w.word())
	old := version < 1
	f := l.Fields
	for _, dimension := range []int{l.Players, l.Teams, l.Civilizations, l.Technologies,
		f.ExtraCounters, f.ExtraOptions, f.Periods, f.RankArrays, f.DiscoveryBytes, f.HistoryTypes,
		f.ExtraFlags, f.CityRefs, f.TrailingCounters} {
		if dimension < 0 || dimension > math.MaxInt32 {
			return 0, errors.New("invalid SDK game field size")
		}
	}
	if f.HistoryTypes > 0 && l.Civilizations == 0 || f.DiscoveryBytes > 0 && l.Technologies == 0 ||
		l.Overrides != nil && f != (GameFields{}) {
		return 0, errors.New("inconsistent SDK game fields")
	}
	if f.CheckVersion && version > f.MaxVersion {
		return 0, fmt.Errorf("unsupported SDK CvGame flags %d", version)
	}
	if l.Overrides != nil {
		w.take(4 * 4)
	}
	if old {
		w.word()
	}
	w.take(4 * int64(22+f.ExtraCounters))
	w.bools(5 + int64(f.ExtraFlags))
	w.take(4 * int64(6+f.ExtraOptions))
	w.text(false)
	ranks := int64(3)*int64(l.Players) + int64(3)*int64(l.Teams)
	if old {
		ranks += int64(l.Players)
	}
	w.take(4 * ranks)
	w.take(int64(f.Periods))
	if f.RankArrays > w.r.Left()/4/l.Teams {
		w.fail("truncated SDK rank arrays")
	}
	w.take(4 * int64(l.Teams) * int64(f.RankArrays))
	w.take(4 * l.InfoWords)
	w.bools(l.InfoBooleans)
	w.take(int64(f.DiscoveryBytes) * int64(l.Technologies))
	w.take(8 * l.InfoPairs)
	for i := 0; i < f.CityRefs && w.err == nil; i++ {
		w.reference(int64(l.Players))
	}
	w.countedText()
	w.countedText()
	for _, kind := range []gameList{deals, selections, votes} {
		w.freeList(kind, l)
		if w.err != nil {
			return 0, fmt.Errorf("SDK Game free-list %d: %w", kind, w.err)
		}
	}
	w.take(8)
	for n := w.count(); n > 0 && w.err == nil; n-- {
		w.take(5 * 4)
		w.text(true)
		w.word()
	}
	if w.word() == math.MaxInt32 {
		w.fail("saved session count overflows on reload")
	}
	w.take(int64(w.count()) * (2 + int64(l.Yields)) * 4)
	w.take(int64(w.count()) * 3 * 4)
	w.take(int64(w.count()) * 2 * 4)
	w.take(int64(w.count()) * 4)
	shrines := w.count()
	if shrines > l.Buildings {
		w.fail("saved shrine count exceeds SDK building arrays")
	}
	w.take(int64(l.Buildings)*8 + 2*4)
	if overrides := l.Overrides; overrides != nil {
		w.infoMatrix(overrides.Leaders, overrides.Traits, 0, true)
		w.infoMatrix(overrides.Civilizations, overrides.BuildingClasses, l.Buildings, false)
		w.infoMatrix(overrides.Civilizations, overrides.UnitClasses, overrides.Units, false)
	}
	w.civilizationHistory(f.HistoryTypes, l.Civilizations)
	w.take(4 * int64(f.TrailingCounters))
	if flags := w.word(); f.CheckVersion && uint32(flags) != f.AIVersion {
		w.fail("unsupported SDK CvGameAI flags")
	}
	w.word()
	if w.err != nil {
		return 0, w.err
	}
	return len(world) - w.r.Left(), nil
}
