//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"math"
	"time"
	"unsafe"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/silvestris"
)

const unitPoseStart = float32(.5)

type unitPoseAnchor struct {
	center       [3]float32
	path         int32
	flags        uint32
	class, group int
}

type unitPoseHistory struct {
	ordinal uint64
	anchor  unitPoseAnchor
	parts   []unitPosePart
}

type unitPoseIdentity struct {
	mesh  *C.x5_unit_mesh
	node  nodeRef
	group *skinBatch
	count int
	rigid *rigidPoseProgram
	slot  int
	skin  bool
}

type unitPosePart struct {
	id       unitPoseIdentity
	from, to [12]float32
	moving   bool
	gpuRigid bool
}

type unitPoseClock struct {
	ready, active bool
	serial        uint64
}

func (w *Window) setUnitPoseClock(phase float32) error {
	clock := &w.poseClock
	var install C.int
	if !clock.ready {
		if phase != 1 {
			return errors.New("pose release before clock registration")
		}
		install = 1
	}
	var failure C.x5_win_error
	if C.x5_unit_pose_clock(w.native, install, C.uint64_t(clock.serial), C.float(phase), &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	clock.ready, clock.active = true, phase < 1
	return nil
}

func (w *Window) ensureUnitPoseClock() error {
	if w.poseClock.ready {
		return nil
	}
	return w.setUnitPoseClock(1)
}

func (w *Window) resetUnitPoseClock() error {
	if !w.poseClock.active {
		return nil
	}
	return w.setUnitPoseClock(1)
}

type unitMotionScene struct {
	lastDraw   time.Time
	sample     uint64
	gpu        bool
	cpuFigures []figureKey
	blocked    map[uint64]bool
	ordinal    uint64
	phase      float32
}

func (p *spatialPart) poseIdentity() (unitPoseIdentity, bool) {
	if !p.visible || !p.hasUnitPlacement() ||
		p.currentSkin != nil || p.currentParticle != nil || p.currentGenerated != nil {
		return unitPoseIdentity{}, false
	}
	id := unitPoseIdentity{mesh: p.mesh, node: p.node, rigid: p.rigidPose, group: p.skinGroup, slot: p.skinSlot}
	if g := p.skinGroup; g != nil {
		if g.mesh == nil || !g.poseProgram || p.skinSlot < 0 || p.skinSlot >= g.count {
			return unitPoseIdentity{}, false
		}
		id.skin, id.count = true, g.count
	} else if prog := p.currentProgram; prog != nil && prog.rawSkin != nil {
		if !prog.poseProgram {
			return unitPoseIdentity{}, false
		}
		id.skin = true
	}
	return id, true
}

func poseContinuous(a, b [12]float32) bool {
	if a == b {
		return true
	}
	for i := 0; i < 9; i += 3 {
		var dot, x, y float64
		for j := i; j < i+3; j++ {
			u, v := float64(a[j]), float64(b[j])
			dot += u * v
			x += u * u
			y += v * v
		}
		if !(dot > 0 && dot*dot >= .5*x*y && x <= 2*y && y <= 2*x) {
			return false
		}
	}
	return true
}

func (h *unitPoseHistory) continues(pass *currentUnitDrawPass) bool {
	return h.continuesFrom(pass, false)
}

func (h *unitPoseHistory) continuesFrom(pass *currentUnitDrawPass, rotated bool) bool {
	if h.ordinal == 0 || h.ordinal+1 != pass.frame || h.anchor != pass.anchor || len(h.parts) != pass.reached {
		return false
	}
	for j := range h.parts {
		p := &pass.figure.parts[j]
		id, ok := p.poseIdentity()
		if !ok || !samePoseCarrier(pass.figure, j, h.parts[j].id, id, rotated) {
			return false
		}
		next := poseMatrix(p.placement.words)
		last := h.parts[j].to
		if id.skin && next != last || !poseContinuous(last, next) {
			return false
		}
	}
	return true
}

func samePoseCarrier(f *spatialFigure, j int, last, next unitPoseIdentity, rotated bool) bool {
	if !rotated {
		return last == next
	}
	c := f.current
	if c == nil || c.spare == nil || j >= len(c.spare.parts) || j >= len(c.spare.geometry) || j >= len(c.geometry) ||
		c.spare.geometry[j] != c.geometry[j] || last.skin != next.skin || last.count != next.count || last.slot != next.slot ||
		(last.group == nil) != (next.group == nil) {
		return false
	}
	old, part := &c.spare.parts[j], &f.parts[j]
	id, ok := old.poseIdentity()
	if !ok || id != last || old.currentProgram != part.currentProgram ||
		!samePoseGeometry(old.resident, part.resident) || old.skinSource != part.skinSource || old.bodyClass != part.bodyClass {
		return false
	}
	if g := last.group; g != nil {
		return g.first == next.group.first && g.key.serial == next.group.key.serial &&
			g.key.generation == next.group.key.generation && g.key.source == next.group.key.source
	}
	return true
}

func samePoseGeometry(a, b *residentSpatial) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.resource != nil && a.resource == b.resource && a.baseUV == b.baseUV &&
		a.auxUV == b.auxUV && a.contourType1 == b.contourType1
}

func poseMatrix(words [12]uint32) (m [12]float32) {
	for i, b := range words {
		m[i] = math.Float32frombits(b)
	}
	return
}

func (id unitPoseIdentity) native() (*C.x5_unit_mesh, unsafe.Pointer) {
	if g := id.group; g != nil {
		return g.mesh, unsafe.Pointer(g.node)
	}
	return id.mesh, unsafe.Pointer(id.node)
}

type unitPoseScratch struct {
	sample   C.uint64_t
	gpu      bool
	cpu      bool
	matrix   [12]float32
	relative [16]float32
	changed  C.int
	failure  C.x5_win_error
}

func (h *unitPoseHistory) sample(pass *currentUnitDrawPass, blend bool, attempt *UnitDrawAttempt, buf *unitPoseScratch) (bool, error) {
	if !blend {
		h.parts = makePoseParts(h.parts, pass.reached)
	}
	h.anchor, h.ordinal = pass.anchor, pass.frame
	buf.cpu = false
	active := false
	for i := range h.parts {
		p := &pass.figure.parts[i]
		track := &h.parts[i]
		id, ok := p.poseIdentity()
		if !ok {
			continue
		}
		last := track.id
		track.id = id
		track.from, track.to = track.to, poseMatrix(p.placement.words)
		track.moving, track.gpuRigid = false, false
		if id.skin {
			if id.slot != 0 {
				continue
			}
			mesh, node := id.native()
			var previous *C.x5_unit_mesh
			if blend {
				previous, _ = last.native()
			}
			stream := p.skinStream
			if id.group != nil {
				stream = id.group.stream
			}
			if C.x5_unit_pose_sample(mesh, node, previous, buf.sample, stream.output(), &buf.changed, &buf.failure) == 0 {
				return false, errors.New(C.GoString(&buf.failure.text[0]))
			}
			track.moving = buf.changed != 0
			buf.gpu = buf.gpu || track.moving
			if track.moving && attempt != nil {
				attempt.PosePalettes++
				if stream != nil {
					attempt.PoseStreamPalettes++
				}
			}
		} else if blend && track.from != track.to {
			track.moving = true
			if p.rigidPose != nil && !p.rigidPose.cpuOnly {
				hardware, err := p.rigidPose.sample(track, buf)
				if err != nil {
					return false, err
				}
				track.gpuRigid = hardware
				buf.gpu = buf.gpu || hardware
				if hardware && attempt != nil {
					attempt.PoseGPURigids++
				}
			}
			if !track.gpuRigid {
				buf.cpu = true
				p.poseMoving = true
				if err := track.apply(unitPoseStart, buf); err != nil {
					return false, err
				}
			}
			if attempt != nil {
				attempt.PoseRigids++
			}
		}
		active = active || track.moving
	}
	return active, nil
}

func makePoseParts(idle []unitPosePart, n int) []unitPosePart {
	clear(idle)
	if n <= cap(idle) {
		return idle[:n]
	}
	return make([]unitPosePart, n)
}

func (p *unitPosePart) apply(phase float32, buf *unitPoseScratch) error {
	if p.id.skin || p.gpuRigid {
		return nil
	}
	mesh, node := p.id.native()
	buf.matrix = p.to
	if phase < 1 {
		for i, x := range p.from {
			buf.matrix[i] = x + (p.to[i]-x)*phase
		}
	}
	if C.x5_unit_mesh_transform(mesh, node, (*C.float)(unsafe.Pointer(&buf.matrix[0])), &buf.failure) == 0 {
		return errors.New(C.GoString(&buf.failure.text[0]))
	}
	return nil
}

func (w *Window) SetWorldMotionSampling(uncapped bool) {
	w.uncappedMotion = uncapped && w.vsyncDisabled
}

func (m *unitMotionScene) sampleDelta(delta float32, uncapped bool, now time.Time) bool {
	last := m.lastDraw
	m.lastDraw = now
	if uncapped && delta == .25 {
		return !last.IsZero() && now.After(last) && now.Sub(last) <= 500*time.Millisecond
	}
	minDelta := float32(1.0 / 30)
	if uncapped {
		minDelta = 1.0 / 60
	}
	return delta >= minDelta && delta < .25
}

func (m *unitMotionScene) publish(w *Window, pub *presentation.UnitFramePublication, ordered []currentUnitDrawPass, attempt *UnitDrawAttempt, rotated bool) error {
	m.cpuFigures = m.cpuFigures[:0]
	m.ordinal, m.sample, m.gpu = 0, 0, false
	frame := pub.Frame
	if !silvestris.GPU() || frame.CaptureWorld || frame.RenderInterfaceOnly || !frame.Camera.PhysicalMain ||
		attempt != nil && attempt.capturePalettes {
		m.lastDraw = time.Time{}
		return nil
	}
	if !m.sampleDelta(frame.Delta, w.uncappedMotion, time.Now()) {
		return nil
	}
	if m.blocked == nil {
		m.blocked = make(map[uint64]bool)
	}
	clear(m.blocked)

	for _, water := range []*presentation.WaterSelection{pub.Reflection, pub.Refraction} {
		if water != nil {
			for _, im := range water.Images {
				for _, c := range im.Casters {
					if c.Kind == presentation.WaterUnitSub {
						m.blocked[c.Serial] = true
					}
				}
			}
		}
	}
	eligible := func(p *currentUnitDrawPass) bool {
		return p.target == nil && p.figure != nil && p.figure.current != nil && p.flag == nil && !p.report.OrdinaryEffect &&
			!p.report.Parent && p.reached > 0 && p.frame == frame.Ordinal
	}
	for i := range ordered {
		pass := &ordered[i]
		if eligible(pass) && (pass.quarantined || len(pass.report.Partial) != 0 || !pass.figure.current.motion.continuesFrom(pass, rotated)) {
			m.blocked[pass.report.Serial] = true
		}
	}
	if w.poseClock.serial == ^uint64(0) {
		return errors.New("resident unit pose sequence exhausted")
	}
	w.poseClock.serial++
	m.sample = w.poseClock.serial
	buf := unitPoseScratch{sample: C.uint64_t(m.sample)}
	m.ordinal, m.phase = frame.Ordinal, unitPoseStart
	for i := range ordered {
		pass := &ordered[i]
		if !eligible(pass) {
			continue
		}
		active, err := pass.figure.current.motion.sample(pass, !m.blocked[pass.report.Serial], attempt, &buf)
		if err != nil {
			return err
		}
		if buf.cpu {
			m.cpuFigures = append(m.cpuFigures, figureKey{serial: pass.report.Serial, member: pass.report.Member})
		}
		if active && attempt != nil {
			attempt.PoseFigures++
		}
	}
	m.gpu = buf.gpu
	if m.gpu {
		return w.setUnitPoseClock(m.phase)
	}
	return nil
}

func posePhase(elapsed time.Duration, delta float32) float32 {
	if !(delta > 0) {
		return 1
	}
	return min(1, unitPoseStart+max(0, float32(elapsed.Seconds())/delta))
}

func (m *unitMotionScene) moving() bool { return m.gpu || len(m.cpuFigures) != 0 }

func (l *Land) CanSampleResidentMotion(frame presentation.UnitFrame, panning bool) bool {
	if l == nil || l.window == nil || !l.window.vsyncDisabled || l.units == nil ||
		l.unitFrameIncarnation != frame.Incarnation || l.unitFrameOrdinal != frame.Ordinal {
		return false
	}
	m := &l.units.motion
	return panning || m.ordinal == frame.Ordinal && m.sample == l.window.poseClock.serial && m.moving() && m.phase < 1
}

func (l *Land) AdvanceResidentPoses(frame presentation.UnitFrame, elapsed time.Duration) (float32, error) {
	if l == nil || l.window == nil || l.units == nil || l.unitFrameIncarnation != frame.Incarnation || l.unitFrameOrdinal != frame.Ordinal {
		return 0, nil
	}
	if err := l.window.check(); err != nil {
		return 0, err
	}
	m := &l.units.motion
	if m.ordinal != frame.Ordinal || m.sample != l.window.poseClock.serial || !m.moving() {
		return 0, nil
	}
	phase := posePhase(elapsed, frame.Delta)
	if phase <= m.phase {
		return 0, nil
	}
	var buf unitPoseScratch
	for _, key := range m.cpuFigures {
		f := l.units.figures[key]
		if f == nil || f.current == nil || f.current.motion.ordinal != frame.Ordinal || len(f.parts) != len(f.current.motion.parts) {
			return 0, errors.New("resident pose lost its installed figure")
		}
		for i := range f.current.motion.parts {
			track := &f.current.motion.parts[i]
			if !track.moving {
				continue
			}
			if id, ok := f.parts[i].poseIdentity(); !ok || id != track.id {
				return 0, errors.New("resident pose lost its installed occurrence")
			}
			if err := track.apply(phase, &buf); err != nil {
				return 0, err
			}
		}
	}
	if m.gpu {
		if err := l.window.setUnitPoseClock(phase); err != nil {
			return 0, err
		}
	}
	m.phase = phase
	return phase, nil
}
