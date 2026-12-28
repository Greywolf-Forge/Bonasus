package save

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

type MapWireLayout struct {
	SDKExtent                                                                                                            bool
	PlotBattleState                                                                                                      bool
	Players, Teams, Yields, UnitAIs, Directions, Builds, CultureLevels, Invisibles, Bonuses, Improvements, FreeIndexMask int
	Fields                                                                                                               MapFields
}

type MapFields struct {
	AxisWords, CultureBytes, WallBytes, OwnershipBytes, BonusBytes int
	CultureRows, CivRows, FaithRows, RegionBytes                   int
	RiverBytes, ExtraFlags, Aids, Detriments, Domains              int
	UnsignedCounts, CheckVersion                                   bool
	MaxVersion, PlotVersion                                        uint32
}

type MapSpan struct{ Bytes, Width, Height, Areas int }

func (w *gameWire) countByte(unsigned bool) int {
	b := w.take(1)
	if b == nil {
		return 0
	}
	if !unsigned && b[0] > math.MaxInt8 {
		w.fail("negative SDK plot array length")
		return 0
	}
	return int(b[0])
}
func (w *gameWire) short() int {
	b := w.take(2)
	if b == nil {
		return 0
	}
	return int(int16(binary.LittleEndian.Uint16(b)))
}

func (w *gameWire) activeArray(count, expected, width int, booleans bool) {
	if count == 0 {
		return
	}
	if count != expected {
		w.fail("saved plot array differs from active SDK dimension")
		return
	}
	size := int64(count) * int64(width)
	if booleans {
		w.bools(size)
	} else {
		w.take(size)
	}
}

func (w *gameWire) plot(l MapWireLayout, x, y int) int32 {
	f := l.Fields
	if version := uint32(w.word()); f.CheckVersion && version > f.PlotVersion {
		w.fail("unsupported SDK CvPlot flags")
		return -1
	}
	if l.PlotBattleState {
		w.take(3 * 4)
	}
	if w.short() != x || w.short() != y {
		w.fail("saved plot coordinates disagree with the map grid")
		return -1
	}
	area := w.word()
	if area < 0 {
		w.fail("saved plot has no assigned SDK area")
		return -1
	}
	w.take(6*2 + 4 + 3*2 + int64(f.CultureBytes+f.RiverBytes))
	w.bools(6 + int64(f.WallBytes+f.ExtraFlags))
	w.take(1 + int64(f.OwnershipBytes) + 6*2 + int64(f.BonusBytes) + 2 + 6*4 + int64(l.Yields)*2)
	cultureRows := f.CultureRows
	if cultureRows == 0 {
		cultureRows = l.Players
	}
	for _, row := range []struct {
		size, width int
		flag        bool
	}{
		{cultureRows, 4, false}, {l.Players, 2, false}, {l.Players, 1, false}, {l.Players, 4, false},
		{l.Teams, 2, false}, {l.Teams, 2, false}, {l.Teams, 2, false}, {l.Teams, 1, false},
		{l.Directions, 1, true}, {l.Teams, 1, true}, {l.Teams, 2, false}, {l.Teams, 2, false},
	} {
		w.activeArray(w.countByte(f.UnsignedCounts), row.size, row.width, row.flag)
	}
	w.text(false)
	w.activeArray(w.count(), l.Builds, 2, false)
	for _, matrix := range []struct{ rows, columns, width int }{{l.Players, l.CultureLevels, 1}, {l.Teams, l.Invisibles, 2}} {
		n := w.countByte(f.UnsignedCounts)
		if n != 0 && n != matrix.rows {
			w.fail("saved plot matrix differs from SDK pointer-array row count")
			return -1
		}
		for i := 0; i < n && w.err == nil; i++ {
			w.activeArray(w.count(), matrix.columns, matrix.width, false)
		}
	}
	if f.Domains != 0 {
		for _, columns := range [...]int{f.Aids, f.Detriments, f.Domains} {
			rows := w.countByte(true)
			if rows != 0 && rows != l.Teams {
				w.fail("saved plot matrix differs from SDK team count")
				return -1
			}
			for i := 0; i < rows && w.err == nil; i++ {
				w.activeArray(w.countByte(true), columns, 2, false)
			}
		}
	}
	if f.CivRows > 0 {
		w.activeArray(w.countByte(false), f.CivRows, 1, true)
		w.activeArray(w.countByte(false), f.CivRows, 1, false)
		w.activeArray(w.countByte(false), f.CivRows, 1, false)
	}
	if f.FaithRows > 0 {
		w.activeArray(w.countByte(false), f.FaithRows, 1, false)
		w.activeArray(w.countByte(false), f.FaithRows, 2, false)
	}
	w.take(int64(f.RegionBytes))
	w.take(int64(w.count()) * 8)
	return area
}

func MapExtent(world []byte, l MapWireLayout) (result MapSpan, err error) {
	if l.SDKExtent {
		return MapSpan{Bytes: len(world)}, nil
	}
	f := l.Fields
	if min(f.AxisWords, f.CultureBytes, f.WallBytes, f.OwnershipBytes, f.BonusBytes, f.RegionBytes,
		f.RiverBytes, f.ExtraFlags, f.Aids, f.Detriments, f.Domains,
		f.CultureRows, f.CivRows, f.FaithRows) < 0 || max(f.CultureRows, f.CivRows, f.FaithRows) > math.MaxInt8 ||
		max(f.Aids, f.Detriments, f.Domains) > math.MaxUint8 || f.Domains == 0 && (f.Aids != 0 || f.Detriments != 0) ||
		f.Domains > 0 && (!f.UnsignedCounts || l.Teams > math.MaxUint8) {
		return result, errors.New("invalid SDK map fields")
	}
	if l.Players <= 0 || l.Teams <= 0 || l.Yields <= 0 || l.UnitAIs <= 0 || l.Directions <= 0 ||
		l.Builds < 0 || l.CultureLevels < 0 || l.Invisibles < 0 || l.Bonuses < 0 || l.Improvements < 0 || l.FreeIndexMask <= 0 {
		return result, errors.New("missing active SDK map dimensions")
	}
	w := gameWire{r: NewReader(world)}
	if version := uint32(w.word()); f.CheckVersion && version > f.MaxVersion {
		return result, fmt.Errorf("unsupported SDK CvMap flags %d", version)
	}
	width, height := w.count(), w.count()

	if width < 1 || height < 1 || width > math.MaxInt16+1 || height > math.MaxInt16+1 || int64(width)*int64(height) > math.MaxInt32 {
		return result, errors.New("saved grid outside native plot-coordinate range")
	}
	w.take(4 * int64(5+f.AxisWords))
	w.bools(2)
	w.take(int64(l.Bonuses) * 8)

	const minFixed = 105
	cells := int64(width) * int64(height)
	minPlot := int64(minFixed) + 2*int64(l.Yields) + int64(f.CultureBytes+f.WallBytes+f.OwnershipBytes+f.BonusBytes+f.RegionBytes)
	minPlot += int64(f.RiverBytes + f.ExtraFlags)
	if f.Domains > 0 {
		minPlot += 3
	}
	if f.CivRows > 0 {
		minPlot += 3
	}
	if f.FaithRows > 0 {
		minPlot += 2
	}
	if l.PlotBattleState {
		minPlot += 3 * 4
	}
	if minPlot > int64(w.r.Left())/cells {
		return result, errors.New("saved grid exceeds its available plot storage")
	}
	refs := make(map[int32]struct{})
	for y := 0; y < height && w.err == nil; y++ {
		for x := 0; x < width && w.err == nil; x++ {
			refs[w.plot(l, x, y)] = struct{}{}
		}
	}
	if w.err != nil {
		return result, fmt.Errorf("saved plot: %w", w.err)
	}
	areas := make(map[int32]int32)
	w.slotRecords(l.FreeIndexMask, func() int32 {
		w.word()
		id := w.word()
		w.take(7 * 4)
		w.bools(1)
		words := (12+int64(l.Yields)+2*int64(l.UnitAIs))*int64(l.Players) + 4*int64(l.Teams) + int64(l.Bonuses) + int64(l.Improvements)
		w.take(words * 4)
		areas[id&int32(l.FreeIndexMask)] = id
		return id
	})
	if w.err != nil {
		return result, fmt.Errorf("saved areas: %w", w.err)
	}
	for ref := range refs {
		key := ref & int32(l.FreeIndexMask)
		id, ok := areas[key]
		if !ok || (ref != key && ref != id) {
			return result, errors.New("saved plot refers to an absent SDK area or generation")
		}
	}
	return MapSpan{Bytes: len(world) - w.r.Left(), Width: width, Height: height, Areas: len(areas)}, nil
}
