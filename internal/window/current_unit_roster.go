//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"slices"

	"bonasusx5/internal/presentation"
)

type unitRoster struct {
	entries   []unitRosterEntry
	positions map[unitRosterKey]int
	bodies    map[uint64]int
}

type unitRosterEntry struct {
	figure *spatialFigure
	unitRosterKey
}

type unitRosterKey struct {
	serial uint64
	member int
}

func (u *unitScene) rememberUnits(census currentUnitCensus, size int) {
	r := &unitRoster{entries: make([]unitRosterEntry, 0, size), positions: make(map[unitRosterKey]int, size), bodies: census.bodies}
	add := func(f *spatialFigure, serial uint64, member int) {
		key := unitRosterKey{serial, member}
		r.positions[key] = len(r.entries)
		r.entries = append(r.entries, unitRosterEntry{f, key})
	}
	for _, b := range census.publication.Bodies {
		parent := u.figures[figureKey{serial: b.Serial, parent: true}]
		add(parent, b.Serial, -1)
		for i := range b.Members {
			m := b.Members[i].Ordinal
			f := u.figures[figureKey{serial: b.Serial, member: m}]
			add(f, b.Serial, m)
		}
	}
	u.roster = r
}

func (e unitRosterEntry) matches(b *presentation.UnitCurrentBody, member int) bool {
	return e.serial == b.Serial && e.member == member && e.figure != nil &&
		e.figure.current != nil && e.figure.current.generation == b.Generation &&
		e.figure.current.incarnation == b.Incarnation
}

func (r *unitRoster) match(pub *presentation.UnitFramePublication) (currentUnitCensus, int, bool) {
	if r == nil || len(pub.Draws) >= len(r.entries) {
		return currentUnitCensus{}, 0, false
	}
	frame := pub.Frame
	issues := 0
	remaining := r.entries
	var checked *presentation.WorldFrame
	for _, b := range pub.Bodies {
		if !currentBodyInFrame(b, &frame, checked) || len(remaining) <= len(b.Members) || !remaining[0].matches(b, -1) {
			return currentUnitCensus{}, 0, false
		}
		checked = b.Camera
		if len(b.Members) == 0 && b.Issue != "" {
			issues++
		}
		remaining = remaining[1:]
		for i := range b.Members {
			ord := b.Members[i].Ordinal
			if ord < 0 || !remaining[i].matches(b, ord) {
				return currentUnitCensus{}, 0, false
			}
		}
		remaining = remaining[len(b.Members):]
	}
	if len(remaining) != 0 {
		return currentUnitCensus{}, 0, false
	}
	return currentUnitCensus{publication: pub, bodies: r.bodies}, issues, true
}

type unitRosterCursor struct {
	entries []unitRosterEntry
}

func (c *unitRosterCursor) reach(l *Land, b *presentation.UnitCurrentBody, key figureKey) (*spatialFigure, error) {
	if len(c.entries) == 0 {
		return l.currentPhysicalFigure(b, key)
	}
	f := c.entries[0].figure
	c.entries = c.entries[1:]
	f.kept = true
	return f, nil
}

type unitRosterSlots struct {
	rows   []int
	passes []int
}

func (s unitRosterSlots) idle() unitRosterSlots {
	return unitRosterSlots{rows: s.rows[:0], passes: s.passes[:0]}
}

func (s *unitRosterSlots) reserve(r *unitRoster, draws []presentation.UnitCurrentDrawSegment) {
	s.rows = slices.Grow(s.rows[:0], len(draws))[:len(draws)]
	s.passes = slices.Grow(s.passes[:0], len(r.entries))[:len(r.entries)]
	clear(s.rows)
	clear(s.passes)
	for i := range draws {
		d := &draws[i]
		if d.Effect != nil || d.Flag != nil {
			continue
		}
		m := d.Member.Ordinal
		if d.Parent != nil {
			m = -1
		} else if m < 0 {
			continue
		}
		if pos, ok := r.positions[unitRosterKey{d.Serial, m}]; ok {
			s.rows[i] = pos + 1
			s.passes[pos] = -1
		}
	}
}

func (s unitRosterSlots) requested(row int) bool {
	return s.passes[row] != 0
}

func (s *currentUnitScratch) admit(key figureKey, pass int) {
	if len(s.slots.passes) > 0 {
		s.slots.passes[pass+len(s.empty)] = pass + 1
		return
	}
	s.seen[key] = pass
}

func (s *currentUnitScratch) lookupUnit(i int, d *presentation.UnitCurrentDrawSegment) (int, bool) {
	if len(s.slots.passes) > 0 {
		row := s.slots.rows[i]
		if row == 0 {
			return 0, false
		}
		pass := s.slots.passes[row-1]
		return pass - 1, pass > 0
	}
	key := figureKey{serial: d.Serial, member: d.Member.Ordinal}
	if d.Parent != nil {
		key = figureKey{serial: d.Serial, parent: true}
	}
	pass, ok := s.seen[key]
	return pass, ok
}

const unitReturnFrames = 32

func (f *spatialFigure) canPark(frame uint64) bool {
	if since := f.current.hiddenSince; since != 0 {
		return frame >= since && frame-since < unitReturnFrames
	}
	if frame == 0 || len(f.parts) == 0 || len(f.parts) != len(f.current.geometry) ||
		len(f.report.Partial) != 0 || f.report.DegradedPrefix {
		return false
	}
	immutable := false
	for i := range f.parts {
		p := &f.parts[i]

		if !p.visible || p.mesh == nil || p.node == nil || p.currentParticle != nil || p.currentGenerated != nil {
			return false
		}

		if p.currentSkin != nil {
			continue
		}
		if p.resident == nil && !p.retainedProgramMesh {
			return false
		}
		immutable = true
	}
	return immutable
}

func (w *Window) finishParkedUnit(f *spatialFigure) {
	for i := range f.parts {
		if p := &f.parts[i]; p.currentSkin != nil {
			w.releaseCurrentPart(p)
			f.current.geometry[i] = currentUnitGeometry{}
		}
	}
}

func (w *Window) parkUnit(f *spatialFigure, frame uint64) error {
	if f.current.hiddenSince != 0 {
		return nil
	}
	if err := w.hideCurrentFigure(f); err != nil {
		return err
	}

	s := scene{w: w}
	for i := range f.parts {
		f.parts[i].drawScalar(&s)
	}
	if s.err != nil {
		return s.err
	}
	f.current.motion = unitPoseHistory{}
	f.current.hiddenSince = frame
	return nil
}
