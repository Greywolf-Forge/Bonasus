//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
#include "scene.h"
*/
import "C"

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/silvestris"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"time"
	"unsafe"
)

type currentUnitFigure struct {
	motion            unitPoseHistory
	spare             *unitDrawStorage
	hiddenSince       uint64
	incarnation       uint32
	mapCaption        bool
	generation, frame uint64
	geometry          []currentUnitGeometry
	refusals          map[currentDrawRefusalKey]struct{}
	targets           map[*spatialImageTarget]*currentUnitTargetDraw
}
type currentUnitGeometry struct {
	generated      nap.CurrentGeometryDataDrawBorrow
	skinData       nap.CurrentGeometryDataDrawBorrow
	skin           nap.CurrentSkinRendererBorrow
	particle       nap.CurrentParticleDataDrawBorrow
	legacyParticle nap.CurrentGeometryDataDrawBorrow
	flagRole       worldFlagPartRole
	flagOwner      nap.CurrentActorView
	allocation     *nap.CurrentGeometryAllocation
	parentRole     presentation.UnitCurrentParentRole
	partition      int
	view           nap.CurrentView
	source         string
	object         uint32
	shadow         bool
}

func (l *Land) currentFigure(body *presentation.UnitCurrentBody, member presentation.UnitCurrentMember) (*spatialFigure, error) {
	if body == nil || body.Incarnation != l.unitFrameIncarnation || body.Serial == 0 || body.Generation == 0 || member.Ordinal < 0 {
		return nil, errors.New("CURRENT figure lacks its physical UnitBody lifetime")
	}
	return l.currentPhysicalFigure(body, figureKey{serial: body.Serial, member: member.Ordinal})
}
func (l *Land) currentPhysicalFigure(body *presentation.UnitCurrentBody, key figureKey) (*spatialFigure, error) {
	if body == nil || body.Incarnation != l.unitFrameIncarnation || body.Serial == 0 || body.Generation == 0 || key.serial != body.Serial || key.ordinaryEffect() || key.flag {
		return nil, errors.New("CURRENT figure lacks its physical UnitBody lifetime")
	}
	f := l.units.figures[key]
	if f != nil && (f.current == nil || f.current.incarnation != body.Incarnation || f.current.generation != body.Generation) {
		l.units.roster = nil
		f.release(l.window, true)
		delete(l.units.figures, key)
		f = nil
	}
	if f == nil {
		l.units.roster = nil
		f = &spatialFigure{current: &currentUnitFigure{incarnation: body.Incarnation, generation: body.Generation}}
		f.report.Serial, f.report.Member, f.report.Parent = body.Serial, key.member, key.parent
		l.units.figures[key] = f
	}
	f.kept = true
	return f, nil
}

func (l *Land) AppendCurrentUnit(reports []UnitFigureReport, body *presentation.UnitCurrentBody, width, height int) ([]UnitFigureReport, error) {
	if err := l.unitViewport(width, height); err != nil {
		return nil, err
	}
	if body == nil {
		return nil, errors.New("missing CURRENT UnitBody publication")
	}
	seen := make(map[int]bool, len(body.Members))
	for _, member := range body.Members {
		if seen[member.Ordinal] {
			return reports, errors.New("duplicate physical CURRENT Sub ordinal")
		}
		seen[member.Ordinal] = true
		f, err := l.currentFigure(body, member)
		if err != nil {
			return reports, err
		}
		if f.current.frame == 0 {
			f.report.Partial = nil
			if member.Issue != "" {
				f.report.Partial = append(f.report.Partial, member.Issue)
			}
		}
		reports = append(reports, f.report)
	}
	if len(body.Members) == 0 && body.Issue != "" {
		reports = append(reports, UnitFigureReport{Serial: body.Serial, Member: -1, Partial: []string{body.Issue}})
	}
	return reports, nil
}

func (l *Land) CanApplyCurrentUnitFrame(publication *presentation.UnitFramePublication) (bool, error) {
	if l == nil || publication == nil || l.units == nil || publication.Frame.Incarnation != l.unitFrameIncarnation || publication.Frame.Ordinal == 0 {
		return false, errors.New("CURRENT frame belongs to another WORLD")
	}
	frame := publication.Frame
	if frame.Ordinal < l.unitFrameOrdinal || [2]int{frame.Camera.Width, frame.Camera.Height} != l.viewport {
		return false, nil
	}
	if err := currentUnitParentProjectionAdmission(publication); err != nil {
		return false, err
	}
	if err := currentUnitGeneratedProjectionAdmission(publication); err != nil {
		return false, err
	}
	if live, err := currentUnitPublicationDrawAlive(publication); err != nil || !live {
		return live, err
	}
	return l.waterPlotDrawAlive(publication)
}

type currentUnitCensus struct {
	publication *presentation.UnitFramePublication
	bodies      map[uint64]int
}

func (c currentUnitCensus) body(serial uint64) *presentation.UnitCurrentBody {
	if pos := c.bodies[serial]; pos != 0 {
		return c.publication.Bodies[pos-1]
	}
	return nil
}

func currentBodyInFrame(body *presentation.UnitCurrentBody, frame *presentation.UnitFrame, checked *presentation.WorldFrame) bool {
	return body != nil && body.Incarnation == frame.Incarnation && body.Frame == frame.Ordinal &&
		body.Camera != nil && (body.Camera == checked || *body.Camera == frame.Camera)
}

func indexCurrentUnits(publication *presentation.UnitFramePublication, seen map[figureKey]int) (currentUnitCensus, int, error) {
	frame := publication.Frame
	bodyIssues := 0
	bodies := make(map[uint64]int, len(publication.Bodies))
	var checked *presentation.WorldFrame
	for i, body := range publication.Bodies {
		if !currentBodyInFrame(body, &frame, checked) || body.Serial == 0 || body.Generation == 0 || bodies[body.Serial] != 0 {
			return currentUnitCensus{}, 0, errors.New("CURRENT body and camera came from different FIFO publications")
		}
		checked = body.Camera
		bodies[body.Serial] = i + 1
		if len(body.Members) == 0 && body.Issue != "" {
			bodyIssues++
		}
		seen[figureKey{serial: body.Serial, parent: true}] = -1
		for _, member := range body.Members {
			key := figureKey{serial: body.Serial, member: member.Ordinal}
			_, duplicate := seen[key]
			if member.Ordinal < 0 || duplicate {
				return currentUnitCensus{}, 0, errors.New("CURRENT lifetime census repeated a physical Sub")
			}
			seen[key] = -1
		}
	}
	return currentUnitCensus{publication: publication, bodies: bodies}, bodyIssues, nil
}

type currentUnitScratch struct {
	seen    map[figureKey]int
	effects map[figureKey]bool
	passes  []currentUnitDrawPass
	empty   []emptyUnitFigure
	slots   unitRosterSlots
}

func (w *Window) takeUnitScratch() currentUnitScratch {
	s := w.unitScratch
	w.unitScratch = currentUnitScratch{}
	if s.seen == nil {
		s.seen = make(map[figureKey]int)
	}
	if s.effects == nil {
		s.effects = make(map[figureKey]bool)
	}
	return s
}

func (w *Window) releaseUnitScratch(s currentUnitScratch) {
	clear(s.seen)
	clear(s.effects)
	clear(s.empty)
	s.empty = s.empty[:0]
	s.slots = s.slots.idle()
	clear(s.passes)
	s.passes = s.passes[:0]
	w.unitScratch = s
}

func (l *Land) ApplyCurrentUnitFrame(publication *presentation.UnitFramePublication, observe, capturePalettes bool) (reports []UnitFigureReport, applied bool, err error) {
	return l.ApplyCurrentUnitFrameInto(nil, publication, observe, capturePalettes)
}

func (l *Land) ApplyCurrentUnitFrameInto(idle []UnitFigureReport, publication *presentation.UnitFramePublication, observe, capturePalettes bool) (reports []UnitFigureReport, applied bool, err error) {
	job := l.newUnitSubmission(idle, publication, observe, capturePalettes)
	return job.commit(l)
}

func (l *Land) newUnitSubmission(idle []UnitFigureReport, publication *presentation.UnitFramePublication, observe, capturePalettes bool) *currentUnitSubmission {
	var attempt *UnitDrawAttempt
	if observe || capturePalettes || l.window.measureAssets || l.window.failurePolicy == Degrade {
		attempt = &UnitDrawAttempt{Timed: l.window.measureAssets, capturePalettes: capturePalettes,
			captureOrdinaryTextures: observe || capturePalettes || l.window.measureAssets}
		if publication != nil {
			attempt.Incarnation, attempt.Ordinal = publication.Frame.Incarnation, publication.Frame.Ordinal
			attempt.Segments, attempt.PartialMessages = len(publication.Draws), len(publication.Partial)
			if len(publication.Partial) != 0 {
				attempt.FirstPartial = publication.Partial[0]
			}
		}
	}
	return &currentUnitSubmission{publication: publication, idle: idle, attempt: attempt}
}

func (job *currentUnitSubmission) commit(l *Land) (reports []UnitFigureReport, applied bool, err error) {
	if err := l.window.check(); err != nil {
		return nil, false, err
	}
	if err := l.window.beginWorldOutput(); err != nil {
		return nil, false, err
	}
	defer l.window.endWorldOutput()
	start := time.Now()
	defer func() {
		err = job.close(l, applied, err)
		reports = job.reports
		if err == nil && applied && l.units != nil {
			l.units.buffers.cost = job.sliced + time.Since(start)
		}
	}()
	if !job.borrowed {
		ready, err := job.start(l, false)
		if err != nil || !ready {
			return nil, false, err
		}
	}
	l.window.backUnitLayer = l.units.buffers.back
	defer func() { l.window.backUnitLayer = false }()
	if err := job.emit(l); err != nil {
		return nil, false, err
	}
	if err := job.finish(l); err != nil {
		return nil, false, err
	}
	return nil, true, job.publish(l)
}

func (job *currentUnitSubmission) start(l *Land, buffered bool) (bool, error) {
	l.appliedUnits = currentUnitCensus{}
	if ready, err := l.CanApplyCurrentUnitFrame(job.publication); err != nil || !ready {
		return false, err
	}
	if err := l.currentUnitFrameLandscapeAdmission(job.publication.Frame); err != nil {
		return false, err
	}
	if err := l.window.resetUnitPoseClock(); err != nil {
		return false, err
	}
	job.scratch = l.window.takeUnitScratch()
	job.borrowed = true
	job.takeBodyMaterial(l)
	l.window.recordPosePages = true
	if buffered {
		l.units.buffers.rotate(l.units)
		job.rotated = true
	}
	return true, job.begin(l)
}

func (job *currentUnitSubmission) close(l *Land, applied bool, err error) error {
	if job.borrowed {

		if e := job.finish(l); e != nil {
			err = errors.Join(err, e)
		}
		if !job.batched && l.units != nil {
			l.units.skinGroups.reset()
		}
		l.window.releaseUnitScratch(job.scratch)
		job.borrowed = false
		if l.window.recordPosePages {
			l.window.recordPosePages = false
			if e := l.window.flushPosePages(job.attempt); e != nil {
				err = errors.Join(err, e)
			}
		}
	}
	job.retainBodyMaterial(l, applied && err == nil)
	if attempt := job.attempt; attempt != nil {
		attempt.finish(applied, err)
		l.window.unitDrawWork.LastAttempt = attempt
	}
	return err
}

type currentUnitSubmission struct {
	diffuse                          bodyDiffuse
	brokenTail                       bool
	hasCaptions                      bool
	publication                      *presentation.UnitFramePublication
	idle, reports                    []UnitFigureReport
	attempt                          *UnitDrawAttempt
	scratch                          currentUnitScratch
	census                           currentUnitCensus
	flagAlive                        map[uint64]bool
	size, bodyIssues                 int
	reused, sparse, open             bool
	borrowed, done, batched, rotated bool
	posed                            bool
	next, nextBatch                  int
	until                            time.Time
	sliced                           time.Duration
}

func (job *currentUnitSubmission) begin(l *Land) (err error) {
	publication, attempt, scratch := job.publication, job.attempt, &job.scratch
	seen, ordered := scratch.seen, scratch.passes
	frame := publication.Frame
	roster := l.units.roster
	census, bodyIssues, reused := roster.match(publication)
	var cursor unitRosterCursor
	size := 0
	if reused {
		cursor.entries = roster.entries
		size = len(cursor.entries)
	} else {
		census, bodyIssues, err = indexCurrentUnits(publication, seen)
		if err != nil {
			return err
		}
		size = len(seen)
	}
	ordinaryAlive, err := indexOrdinaryEffectLifetimes(publication.OrdinaryEffects, scratch.effects)
	if err != nil {
		return err
	}
	flagAlive, err := currentWorldFlagLifetimes(publication.WorldFlags)
	if err != nil {
		return err
	}
	if err := l.applyUnitCameraFrame(frame.Camera); err != nil {
		return err
	}
	if err := l.drawTerrainPlanes(publication); err != nil {
		return err
	}
	pool, err := l.window.SharedGeometryResidency()
	if err != nil {
		return err
	}
	if err := pool.currentSkinDrawScope(); err != nil {
		return err
	}
	if l.window.measureAssets {
		l.window.unitDrawWork.Frames++
		if frame.Ordinal == l.unitFrameOrdinal {
			l.window.unitDrawWork.RepeatedOrdinals++
		}
	}

	capacity := currentUnitPassCapacity(size, len(l.units.figures), ordinaryAlive.count(), len(l.units.flags), len(flagAlive))
	ordered = slices.Grow(ordered, capacity)
	job.open = true
	job.size, job.census, job.bodyIssues, job.reused, job.flagAlive = size, census, bodyIssues, reused, flagAlive
	defer func() { scratch.passes = ordered }()
	sparse := silvestris.X2() && len(publication.Draws) < size
	job.sparse = sparse
	if reused {
		scratch.slots.reserve(roster, publication.Draws)
		if attempt != nil {
			attempt.ReusedUnitFigures = size
		}
	} else if sparse {
		markUnitDraws(seen, publication.Draws)
	}
	for _, body := range publication.Bodies {
		parentKey := figureKey{serial: body.Serial, parent: true}
		parent, err := cursor.reach(l, body, parentKey)
		if err != nil {
			return err
		}
		if !sparse || !scratch.deferEmpty(parentKey, parent, len(ordered)) {
			parentPass, err := l.beginCurrentUnitFigure(parent, body, UnitFigureReport{Serial: body.Serial, Parent: true})
			if err != nil {
				return err
			}
			parentPass.attempt = attempt

			parentPass.unitLight, parentPass.mechLight = body.UnitLight, body.MechLight
			parentPass.canonicalSun = body.UnitLight.Provenance()
			scratch.admit(parentKey, len(ordered))
			ordered = append(ordered, parentPass)
		}
		for i := range body.Members {
			member := &body.Members[i]
			key := figureKey{serial: body.Serial, member: member.Ordinal}
			f, err := cursor.reach(l, body, key)
			if err != nil {
				return err
			}
			if sparse && member.Issue == "" && scratch.deferEmpty(key, f, len(ordered)) {
				continue
			}

			if reused && member.Issue == "" && !scratch.slots.requested(len(ordered)+len(scratch.empty)) && f.canPark(frame.Ordinal) {
				if err := l.window.parkUnit(f, frame.Ordinal); err != nil {
					return err
				}
				if attempt != nil {
					attempt.HiddenUnitFigures++
				}
				scratch.empty = append(scratch.empty, emptyUnitFigure{len(ordered) + len(scratch.empty), f, key.serial, key.member, false})
				continue
			}
			if attempt != nil && reused && f.current.hiddenSince != 0 && scratch.slots.requested(len(ordered)+len(scratch.empty)) {
				attempt.ReturningUnitFigures++
			}
			f.current.hiddenSince = 0

			pass := worldUnitMemberPass(f, body, *member)
			pass.attempt = attempt
			scratch.admit(key, len(ordered))
			ordered = append(ordered, pass)
		}
	}
	for key, figure := range l.units.figures {
		if !key.ordinaryEffect() {
			continue
		}
		pass, err := l.beginRetainedFigure(figure, frame.Ordinal, UnitFigureReport{OrdinaryEffect: true})
		if err != nil {
			return err
		}
		pass.attempt = attempt
		seen[key] = len(ordered)
		ordered = append(ordered, pass)
	}
	for serial, flag := range l.units.flags {
		if flag.body.current == nil {
			continue
		}

		flag, err := l.currentWorldFlagFigure(serial, frame.Incarnation)
		if err != nil {
			return err
		}
		pass, err := l.beginCurrentWorldFlag(flag, frame.Ordinal)
		if err != nil {
			return err
		}
		pass.attempt = attempt
		seen[figureKey{flag: true, serial: serial}] = len(ordered)
		ordered = append(ordered, pass)
	}
	return nil
}

func (job *currentUnitSubmission) emit(l *Land) error {
	if job.done {
		return nil
	}
	publication, attempt, scratch := job.publication, job.attempt, &job.scratch
	frame, census, flagAlive := publication.Frame, job.census, job.flagAlive
	seen, ordered := scratch.seen, scratch.passes
	ordinaryAlive := ordinaryLifetimes{scratch.effects, publication.OrdinaryEffects.Symbols}
	defer func() { scratch.passes = ordered }()
	first := job.next
	for job.next < len(publication.Draws) {
		if !job.until.IsZero() && job.next != first && time.Now().After(job.until) {
			return nil
		}
		segmentIndex := job.next
		segment := publication.Draws[segmentIndex]
		job.next++
		if attempt != nil {
			attempt.reach(segmentIndex, segment)
		}
		if err := currentDegradedSegmentAdmission(attempt, segment); err != nil {
			return err
		}
		if segment.Flag != nil {
			if segment.Parent != nil || segment.Effect != nil || segment.Serial == 0 || segment.Serial != segment.Flag.State.Serial || segment.SourceKey != segment.Flag.SourceKey {
				return errors.New("CURRENT Flag draw changed its reached identity or sort key")
			}
			if publication.WorldFlags.Complete && !flagAlive[segment.Serial] {
				return errors.New("CURRENT Flag draw lost its actual plot-holder lifetime")
			}
			camera, err := currentUnitDrawCamera(publication, segment.ViewIndex)
			if err != nil {
				return err
			}
			key := figureKey{flag: true, serial: segment.Serial}
			index, present := seen[key]
			if !present {
				flag, err := l.currentWorldFlagFigure(segment.Serial, frame.Incarnation)
				if err != nil {
					return err
				}
				pass, err := l.beginCurrentWorldFlag(flag, frame.Ordinal)
				if err != nil {
					return err
				}
				pass.attempt = attempt
				index = len(ordered)
				seen[key] = index
				ordered = append(ordered, pass)
			}
			ordered[index].report.DegradedPrefix = ordered[index].report.DegradedPrefix || (attempt != nil && attempt.Degraded != 0)
			job.startBodyMaterial(&ordered[index])
			complete, err := l.appendCurrentWorldFlag(&ordered[index], segment.Flag, camera,
				cameraImageShift(frame.Camera, camera, float64(frame.PlotSize)), frame.PlotSize)
			job.endBodyMaterial(&ordered[index], complete && err == nil)
			if err != nil {
				return err
			}
			if !complete {
				if l.window.isolateRefusedSegment(&ordered[index]) {
					continue
				}
				if attempt != nil {
					attempt.Stopped = true
					partial := ordered[index].report.Partial
					if len(partial) != 0 {
						attempt.FailureReason = partial[len(partial)-1]
					}
				}
				break
			}
			if attempt != nil {
				attempt.completeSegment()
			}
			continue
		}
		if segment.Effect != nil {
			if segment.Parent != nil {
				return errors.New("CURRENT draw mixes ordinary and Parent identities")
			}
			if err := segment.Effect.Validate(); err != nil {
				return err
			}
			key := figureKey{effect: segment.Effect.Identity, generatedEffect: segment.Effect.GeneratedRoot}
			if publication.OrdinaryEffects.Complete && !ordinaryAlive.has(key) {
				return errors.New("ordinary DRAW lost its actual root lifetime before publication")
			}
			if segment.SourceKey != segment.Effect.SourceKey {
				return errors.New("ordinary draw changed its reached sort key")
			}
			camera, err := currentUnitDrawCamera(publication, segment.ViewIndex)
			if err != nil {
				return err
			}
			index, present := seen[key]
			if !present {
				figure, err := l.currentOrdinaryFigure(key, frame.Incarnation)
				if err != nil {
					return err
				}
				pass, err := l.beginRetainedFigure(figure, frame.Ordinal, UnitFigureReport{OrdinaryEffect: true})
				if err != nil {
					return err
				}
				pass.attempt = attempt
				index = len(ordered)
				seen[key] = index
				ordered = append(ordered, pass)
			}
			ordered[index].report.DegradedPrefix = ordered[index].report.DegradedPrefix || (attempt != nil && attempt.Degraded != 0)
			job.diffuse = diffuseUnknown
			job.brokenTail = true
			job.hasCaptions = job.hasCaptions || ordered[index].figure.current.mapCaption
			complete, err := l.appendCurrentOrdinaryEffect(&ordered[index], segment.Effect, camera,
				cameraImageShift(frame.Camera, camera, float64(frame.PlotSize)), frame.PlotSize)
			if err != nil {
				return err
			}
			if !complete {
				if l.window.isolateRefusedSegment(&ordered[index]) {
					continue
				}
				if attempt != nil {
					attempt.Stopped = true
					partial := ordered[index].report.Partial
					if len(partial) != 0 {
						attempt.FailureReason = partial[len(partial)-1]
					}
				}
				break
			}
			if attempt != nil {
				attempt.completeSegment()
			}
			continue
		}
		body := census.body(segment.Serial)
		passIndex, present := scratch.lookupUnit(segmentIndex, &segment)
		if body == nil || segment.Generation != body.Generation || !present || passIndex < 0 {
			return errors.New("CURRENT draw segment lost its physical Parent/Sub lifetime")
		}
		camera, err := currentUnitDrawCamera(publication, segment.ViewIndex)
		if err != nil {
			return err
		}

		pass := &ordered[passIndex]
		pass.report.DegradedPrefix = pass.report.DegradedPrefix || (attempt != nil && attempt.Degraded != 0)
		if pass.quarantined {
			job.diffuse = diffuseUnknown
			if segment.Parent != nil {
				return errors.New("isolated Unit suffix changed to a Parent receiver")
			}
			if err := validateIsolatedUnitMember(segment.Member); err != nil {
				if attempt != nil {
					attempt.Stopped = true
				}
				return err
			}
			if attempt != nil {
				attempt.SkippedDegradedSegments++
			}
			continue
		}
		shift := cameraImageShift(frame.Camera, camera, float64(frame.PlotSize))
		var complete bool
		job.startBodyMaterial(pass)
		if segment.Parent != nil {
			complete, err = l.appendCurrentUnitParent(&ordered[passIndex], segment.Parent, camera, shift, frame.PlotSize)
		} else {
			complete, err = l.appendCurrentUnitMember(&ordered[passIndex], body, segment.Member, camera, shift, frame.PlotSize)
		}
		job.endBodyMaterial(pass, complete && err == nil)
		if err != nil {
			return err
		}
		if !complete {
			if ordered[passIndex].isolateAdmission(l.window.failurePolicy) {

				continue
			}
			if l.window.isolateRefusedSegment(pass) {
				continue
			}
			if attempt != nil {
				attempt.Stopped = true
				partial := ordered[passIndex].report.Partial
				if len(partial) != 0 {
					attempt.FailureReason = partial[len(partial)-1]
				}
			}

			break
		}
		if attempt != nil {
			attempt.completeSegment()
		}
	}
	job.done = true
	return nil
}

func (job *currentUnitSubmission) finish(l *Land) (err error) {
	if !job.open {
		return nil
	}
	job.open = false
	publication, attempt, ordered := job.publication, job.attempt, job.scratch.passes
	frame := publication.Frame

	if silvestris.X2() {
		for i := range ordered {
			pass := &ordered[i]
			if pass.flag != nil || pass.report.OrdinaryEffect {
				if e := l.window.hideFigureTail(pass); e != nil {
					err = errors.Join(err, e)
				}
			}
		}
	}
	reports := l.finishCurrentUnitRows(job.idle, ordered, job.scratch.empty, frame.Ordinal, job.bodyIssues, attempt)
	l.retireCurrentOrdinaryEffects(ordinaryLifetimes{job.scratch.effects, publication.OrdinaryEffects.Symbols}, publication.OrdinaryEffects.Complete, frame.Incarnation)
	l.retireCurrentWorldFlags(job.flagAlive, publication.WorldFlags.Complete, frame.Incarnation)
	for _, body := range publication.Bodies {
		if len(body.Members) == 0 && body.Issue != "" {
			row := UnitFigureReport{Serial: body.Serial, Member: -1, Partial: []string{body.Issue}}
			reports = append(reports, row)
			if attempt != nil {
				attempt.addFigure(row)
			}
		}
	}
	job.reports = reports
	return err
}

func (job *currentUnitSubmission) batches(l *Land) error {
	if job.batched {
		return nil
	}
	if job.nextBatch == 0 {
		if err := l.collectSkinBatches(job.publication.Frame, job.scratch.passes); err != nil {
			return err
		}
	}
	return job.submitSkinBatches(l)
}

func (job *currentUnitSubmission) preparePoses(l *Land) error {
	if job.posed {
		return nil
	}
	if err := job.batches(l); err != nil {
		return err
	}
	if err := l.units.motion.publish(l.window, job.publication, job.scratch.passes, job.attempt, job.rotated); err != nil {
		return err
	}
	l.window.recordPosePages = false
	if err := l.window.flushPosePages(job.attempt); err != nil {
		return err
	}
	job.posed = true
	return nil
}

func (job *currentUnitSubmission) publish(l *Land) error {
	publication := job.publication
	frame := publication.Frame
	if err := job.preparePoses(l); err != nil {
		return err
	}

	if !job.reused {
		l.units.roster = nil

		for key, f := range l.units.figures {
			if key.ordinaryEffect() {
				continue
			}
			_, live := job.scratch.seen[key]
			if f.current != nil && (!live || f.current.incarnation != frame.Incarnation) {
				f.release(l.window, true)
				delete(l.units.figures, key)
			}
		}
		if job.sparse {
			l.units.rememberUnits(job.census, job.size)
		}
	}
	if err := l.applyGlobeTint(publication, frame.Camera.Script.PrepareGlobe); err != nil {
		return err
	}
	if l.unitDetail != publication.Detail {
		if err := l.updateCultureDetail(publication.Detail); err != nil {
			return err
		}
		l.unitDetail = publication.Detail
		l.units.route.surface = nil
		if cursor := l.units.selection; cursor != nil {
			if err := l.advanceSelection(cursor, 0, false); err != nil {
				return err
			}
		}
	}
	if silvestris.GPU() {
		l.units.pan.capture(job.scratch.passes)
	}
	l.unitFrameOrdinal = frame.Ordinal
	if err := l.updateUnitCamera(); err != nil {
		return err
	}
	if err := l.displayMapCaptions(job.hasCaptions, publication.OrdinaryEffects, frame); err != nil {
		return err
	}
	if job.rotated {
		s := scene{w: l.window}
		s.set(l.units.camera, "set_cull_mask", l.units.buffers.mask(mappedRenderLayers))
		if s.err != nil {
			return s.err
		}
	}

	if l.fullWater != nil {
		l.appliedUnits = job.census
	}
	return nil
}

func (l *Land) finishCurrentUnitReports(idle []UnitFigureReport, ordered []currentUnitDrawPass, bodyIssues int, attempt *UnitDrawAttempt) []UnitFigureReport {
	return l.finishCurrentUnitRows(idle, ordered, nil, 0, bodyIssues, attempt)
}

type emptyUnitFigure struct {
	index  int
	figure *spatialFigure
	serial uint64
	member int
	parent bool
}

func markUnitDraws(seen map[figureKey]int, draws []presentation.UnitCurrentDrawSegment) {
	for i := range draws {
		d := &draws[i]
		if d.Effect != nil || d.Flag != nil {
			continue
		}
		key := figureKey{serial: d.Serial, member: d.Member.Ordinal}
		if d.Parent != nil {
			key = figureKey{serial: d.Serial, parent: true}
		}
		if seen[key] == -1 {
			seen[key] = -2
		}
	}
}

func (s *currentUnitScratch) deferEmpty(key figureKey, f *spatialFigure, passes int) bool {

	if len(f.parts) != 0 || len(f.current.geometry) != 0 {
		return false
	}
	row := passes + len(s.empty)
	if len(s.slots.passes) != 0 {
		if s.slots.requested(row) {
			return false
		}
	} else if s.seen[key] != -1 {
		return false
	}
	s.empty = append(s.empty, emptyUnitFigure{row, f, key.serial, key.member, key.parent})
	return true
}

func (l *Land) finishCurrentUnitRows(idle []UnitFigureReport, ordered []currentUnitDrawPass, empty []emptyUnitFigure, frame uint64, bodyIssues int, attempt *UnitDrawAttempt) []UnitFigureReport {
	n := len(ordered) + len(empty)
	if n == 0 && bodyIssues == 0 {
		return nil
	}
	size := n + bodyIssues
	var rows []UnitFigureReport
	if cap(idle) < size {

		capacity := max(size, cap(idle)+cap(idle)/8)
		rows = make([]UnitFigureReport, n, capacity)
	} else {
		rows = idle[:n]
	}
	cursor := 0
	for i := range rows {
		if len(empty) != 0 && empty[0].index == i {
			e := empty[0]
			empty = empty[1:]
			if e.figure.current.hiddenSince == frame && frame != 0 {
				l.window.finishParkedUnit(e.figure)
			}
			rows[i] = UnitFigureReport{Serial: e.serial, Member: e.member, Parent: e.parent}
			e.figure.current.frame, e.figure.report = frame, rows[i]
		} else {
			rows[i] = l.endCurrentUnitMember(&ordered[cursor])
			cursor++
		}
		if attempt != nil {
			attempt.addFigure(rows[i])
		}
	}
	return rows
}

func currentUnitPassCapacity(units, retainedFigures, liveEffects, retainedFlags, liveFlags int) int {
	effects := min(liveEffects, max(0, retainedFigures-units))
	return units + effects + min(retainedFlags, liveFlags)
}

func currentUnitDrawCamera(publication *presentation.UnitFramePublication, index int) (presentation.WorldFrame, error) {
	if index < 0 || index >= len(publication.Views) {
		return presentation.WorldFrame{}, errors.New("CURRENT draw reached a missing retained view")
	}
	camera := publication.Views[index]
	expected := publication.Frame.Camera
	expected.Eye[0], expected.Eye[1] = camera.Eye[0], camera.Eye[1]
	if camera != expected {
		return presentation.WorldFrame{}, errors.New("CURRENT draw view changed the shared physical camera")
	}
	for _, value := range []float64{camera.Eye[0], camera.Eye[1]} {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return presentation.WorldFrame{}, errors.New("nonfinite CURRENT retained view translation")
		}
	}
	return camera, nil
}

type currentUnitDrawPass struct {
	material         bodyMaterialPrefix
	deferredMaterial bool
	contact          *unitGroundContact
	anchor           unitPoseAnchor
	target           *currentUnitTargetDraw
	context          currentDrawContext
	sourceCapture    func(*spatialPart, [11]uint32) error
	sourceStencil    [11]uint32
	attempt          *UnitDrawAttempt
	figure           *spatialFigure
	frame            uint64
	reached          int
	report           UnitFigureReport
	admission        *currentDrawAdmissionRefusal
	quarantined      bool
	flag             *worldFlagFigure

	deferAlpha bool

	canonicalSun nap.CurrentEffectProvenance
	unitLight    *nap.CurrentLightCapture
	mechLight    *nap.CurrentLightCapture
	mapCamera    presentation.WorldFrame
	plotScene    *plotCurrentScene
	plotFog      *currentMapFogState

	prepareTexture func(nap.CurrentView, int, int) error
}

func (l *Land) beginCurrentUnitMember(f *spatialFigure, body *presentation.UnitCurrentBody, member presentation.UnitCurrentMember) (currentUnitDrawPass, error) {
	pass := worldUnitMemberPass(f, body, member)
	return l.beginCurrentUnitFigure(f, body, pass.report)
}

func worldUnitMemberPass(f *spatialFigure, body *presentation.UnitCurrentBody, member presentation.UnitCurrentMember) currentUnitDrawPass {
	report := UnitFigureReport{Serial: body.Serial, Member: member.Ordinal}
	if member.Issue != "" {
		report.Partial = append(report.Partial, member.Issue)
	}
	return currentUnitDrawPass{
		figure: f, frame: body.Frame, report: report,
		anchor:       unitPoseAnchor{member.Spatial.Center, member.Path, member.Flags, member.RenderClass, member.MeshGroup},
		canonicalSun: member.ModelLight,
	}
}
func (l *Land) beginCurrentUnitFigure(f *spatialFigure, body *presentation.UnitCurrentBody, report UnitFigureReport) (currentUnitDrawPass, error) {
	return l.beginCurrentFigure(f, body.Frame, report)
}
func (l *Land) beginCurrentFigure(f *spatialFigure, frame uint64, report UnitFigureReport) (currentUnitDrawPass, error) {
	return l.window.beginCurrentFigure(f, frame, report)
}

func (l *Land) beginRetainedFigure(f *spatialFigure, frame uint64, report UnitFigureReport) (currentUnitDrawPass, error) {
	if !silvestris.X2() {
		return l.beginCurrentFigure(f, frame, report)
	}
	return currentUnitDrawPass{figure: f, frame: frame, report: report}, nil
}

func (w *Window) hideFigureTail(pass *currentUnitDrawPass) error {
	s := scene{w: w}
	for i := pass.reached; i < len(pass.figure.parts); i++ {
		p := &pass.figure.parts[i]
		if p.visible && p.node != nil {
			s.set(p.node, "set_visible", false)
			if s.err != nil {
				return s.err
			}
			p.visible = false
		}
	}
	return nil
}

func (w *Window) beginCurrentFigure(f *spatialFigure, frame uint64, report UnitFigureReport) (currentUnitDrawPass, error) {
	pass := currentUnitDrawPass{figure: f, frame: frame, report: report}
	if err := w.hideCurrentFigure(f); err != nil {
		return currentUnitDrawPass{}, err
	}
	return pass, nil
}

func (l *Land) hideCurrentFigure(f *spatialFigure) error {
	return l.window.hideCurrentFigure(f)
}

func (w *Window) hideCurrentFigure(f *spatialFigure) error {
	s := scene{w: w}
	for index := range f.parts {
		if part := &f.parts[index]; part.node != nil {
			s.set(part.node, "set_visible", false)
			part.visible = false
		}
	}
	return s.err
}
func (l *Land) endCurrentUnitMember(pass *currentUnitDrawPass) UnitFigureReport {
	return l.endCurrentFigure(pass, pass.report.OrdinaryEffect || pass.report.WorldFlag)
}

func (l *Land) endCurrentFigure(pass *currentUnitDrawPass, retainUnreached bool) UnitFigureReport {
	return l.window.endCurrentFigure(pass, retainUnreached)
}

func (w *Window) endCurrentFigure(pass *currentUnitDrawPass, retainUnreached bool) UnitFigureReport {
	f := pass.figure
	if !retainUnreached {
		for index := pass.reached; index < len(f.parts); index++ {
			w.releaseCurrentPart(&f.parts[index])
		}
		f.parts = f.parts[:pass.reached]
		f.current.geometry = f.current.geometry[:pass.reached]
	}

	f.current.frame, f.report = pass.frame, pass.report
	if pass.flag != nil {
		pass.flag.report.Pending = slices.Clone(pass.report.Partial)
	}
	return pass.report
}

func (l *Land) appendCurrentUnitMember(pass *currentUnitDrawPass, body *presentation.UnitCurrentBody, member presentation.UnitCurrentMember, camera presentation.WorldFrame, shift vec3, plotSize float32) (bool, error) {
	if member.RestingOnLand && silvestris.X2() && pass.target == nil && l.source != nil && len(body.Members) == 1 {
		if h, _ := l.source.LightingSource(); h != nil {
			z, err := h.HeightAt(member.Spatial.Center, false)
			if err == nil && z > h.WaterElevation() {
				contact := unitGroundContact{ground: z}
				pass.contact = &contact
				start := pass.reached
				ok, err := l.drawCurrentUnitMember(pass, body, member, camera, shift, plotSize)
				pass.contact = nil
				if !ok || err != nil {
					return ok, err
				}
				return true, contact.place(l.window, pass.figure.parts[start:pass.reached], plotSize)
			}
		}
	}
	return l.drawCurrentUnitMember(pass, body, member, camera, shift, plotSize)
}

func (l *Land) drawCurrentUnitMember(pass *currentUnitDrawPass, body *presentation.UnitCurrentBody, member presentation.UnitCurrentMember, camera presentation.WorldFrame, shift vec3, plotSize float32) (bool, error) {
	defer l.units.currentRawDraw.Release()

	if member.Issue != "" && !slices.Contains(pass.report.Partial, member.Issue) {
		pass.report.Partial = append(pass.report.Partial, member.Issue)
	}
	for _, view := range member.Views {
		if pass.attempt != nil {
			pass.attempt.FailureViewSource = view.Source
		}
		if view.Packet != nil {
			complete, err := l.appendCurrentUnitPacket(pass, body, member, view, camera, shift, plotSize)
			if err != nil || !complete {
				return complete, err
			}
			continue
		}
		if view.Generated != nil {
			if pass.report.DegradedPrefix {
				if pass.attempt != nil {
					pass.attempt.Stopped = true
				}
				return false, errors.New("DEGRADE reached unqualified generated Geometry after RAW admission refusal")
			}
			if err := l.appendCurrentGeneratedTextured(pass, view, int32(member.RenderClass), camera, shift, plotSize); err != nil {
				if view.Generated.Packet != nil {

					if currentRefusal(err) {
						pass.report.Partial = append(pass.report.Partial, err.Error())
						return false, nil
					}
					return false, err
				}
				return parentDrawFailure(pass, err)
			}
			continue
		}
		if view.Tree == nil || view.View.Space != -1 {
			return false, errors.New("CURRENT Unit role lacks its immutable world-space view")
		}
		var pose *nap.Pose
		var err error
		if !view.Cull.IsZero() {
			if err = view.Cull.CheckCamera(nap.OrdinaryCurrentCullCamera(camera.CurrentShaderDrawCamera())); err != nil {
				return false, err
			}
		}
		eye := nap.NIFVec3{X: float32(camera.Eye[0]), Y: float32(camera.Eye[1]), Z: float32(camera.Eye[2])}
		var basis nap.NIFMatrix3Raw
		for column, vector := range [3][3]float64{camera.Forward, camera.Up, camera.Right} {
			for row := range 3 {
				basis[3*row+column] = float32(vector[row])
			}
		}
		bind := func(span nap.CurrentCullProjection) error {
			started := l.window.assetStart()
			if span.IsZero() {
				pose, err = l.units.currentRawDraw.Bind(view.Tree, view.View)
			} else {
				pose, err = l.units.currentRawDraw.BindCull(view.Tree, view.View, span)
			}
			l.window.unitDrawWork.ViewConstruct.record(started, 0, err != nil)
			if err != nil {
				return err
			}
			pose.Viewpoint, pose.CameraBasis = &eye, &basis
			started = l.window.assetStart()
			err = pose.ObserveShaderDraw()
			l.window.unitDrawWork.ViewObserve.record(started, 0, err != nil)
			return err
		}
		count := view.Cull.Len()
		if view.Cull.IsZero() {
			if err := bind(nap.CurrentCullProjection{}); err != nil {
				return false, err
			}
			count = len(pose.Shapes)
		}
		var item nap.CurrentDrawObject
		drawRow := func(index int) (bool, error) {
			var shape *nap.RestShape
			if view.Cull.IsZero() {
				shape = &pose.Shapes[index]
				item = nap.CurrentDrawObject{View: view.View, Source: view.Source, Object: int(shape.Object)}
				if !view.Tree.VisibleFrom(view.View.Root, int(shape.Object)) {
					return true, nil
				}
			} else {
				item, err = view.Cull.Row(index)
				if err != nil || item.Source != view.Source {
					return false, errors.New("Unit legacy view changed its executed output occurrence")
				}
				span, err := view.Cull.Slice(index, index+1)
				if err != nil {
					return false, err
				}

				if item.Particle || item.LegacyParticle {
					if item.View != view.View {
						return false, errors.New("Unit particle changed its executed view")
					}
					if err := view.Tree.CheckCullDrawOccurrence(item); err != nil {
						return false, err
					}
					if pass.report.DegradedPrefix {
						if pass.attempt != nil {
							pass.attempt.Stopped = true
						}
						return false, errors.New("DEGRADE reached unqualified particle after RAW admission refusal")
					}
					if err := l.appendCurrentOrdinaryDrawObjectSpan(pass, view.Tree, item, span, int32(member.RenderClass), camera, shift, plotSize); err != nil {
						return false, err
					}
					return true, nil
				}
				if err := bind(span); err != nil {
					return false, err
				}
				if len(pose.Shapes) != 1 || int(pose.Shapes[0].Object) != item.Object {
					return false, errors.New("Unit legacy view lost its reached Geometry receiver")
				}
				if err := pose.BindCullDrawOccurrence(0); err != nil {
					return false, err
				}
				shape = &pose.Shapes[0]
			}
			if pass.report.DegradedPrefix {

				if err := currentRawIsolationBorrows(view.Tree, int(shape.Object)); err != nil {
					if pass.attempt != nil {
						pass.attempt.Stopped = true
					}
					return false, err
				}
			}
			key := currentUnitGeometry{view: view.View, source: view.Source, object: shape.Object, shadow: view.Shadow}
			shader, err := view.Tree.GeometryShader(int(shape.Object))
			if err != nil {
				return false, err
			}
			var b8Present bool
			if shader == nil {
				handle, err := view.Tree.GeometrySkin(int(shape.Object))
				if err != nil {
					return false, err
				}
				b8Present = handle != nil
				if handle != nil {

					if err := l.appendCurrentDefaultSkinObject(pass, view.Tree, pose, item, shape, handle, int32(member.RenderClass), shift, plotSize, true, view.Shadow); err != nil {
						return currentUnitDefaultSkinFailure(pass, fmt.Errorf("%s Geometry%d: %w", view.Source, shape.Object, err))
					}
					if pass.attempt != nil {
						pass.attempt.UnitCPUSkinShapes++
					}
					l.report.UnitPoseSamples++
					return true, nil
				}
				if handle == nil && shape.Bones == 0 {

					inputs := currentRigidTreeOperands{tree: view.Tree, pose: pose, object: int(shape.Object)}
					if err := l.appendCurrentUnitRigidView(pass, member, view, inputs, *shape, shift, plotSize); err != nil {
						return parentDrawFailure(pass, fmt.Errorf("%s Geometry%d: %w", view.Source, shape.Object, err))
					}
					return true, nil
				}
			}

			if shader != nil {
				handle, err := view.Tree.GeometrySkin(int(shape.Object))
				if err != nil {
					return false, err
				}
				b8Present = handle != nil
				selection, selected := shape.CurrentShaderSelection()
				if handle != nil && selected && isCurrentMechNonShader(selection.Technique) {

					context := l.currentDrawContext(plotSize, shift)
					if pass.target != nil {
						context = pass.context
					}
					input := fixedMechTree{currentUnitNamedSkinTreeOperands{view.Tree, pose, shape}, item.View}
					read := func(t *nap.CurrentShaderTechnique, index int) (nap.CurrentShaderParameterSnapshot, error) {
						return input.ShaderParameterSnapshot(t, index, view.ShaderParameters)
					}
					if done, err := context.drawFixedMechSkin(pass, input, *shape, key, int32(member.RenderClass), plotUnitLayer, read); err != nil || !done {
						return done, err
					}
					return true, nil
				}
				if handle == nil && selected && selection.Technique != nil &&
					(selection.Technique.Source().EffectSHA256 == currentFlagEffectSHA || isCurrentMechNonShader(selection.Technique)) {
					if pass.target != nil {
						return false, &nap.UnsupportedCurrent{Operation: "Water Unit named rigid tree requires a clipped program"}
					}
					if done, err := l.appendUnitNamedRigid(pass, body, member, view, pose, shape, nil, shift, plotSize); err != nil || !done {
						return done, err
					}
					return true, nil
				}
			}
			complete, drawErr := l.appendCurrentUnitSelectedSkin(
				currentUnitNamedSkinTreeOperands{tree: view.Tree, pose: pose, shape: shape},
				pass, view, pose, shape, key, shader != nil, b8Present, body, member, plotSize, shift)
			if drawErr != nil || !complete {
				return complete, drawErr
			}
			return true, nil
		}
		for index := 0; index < count; index++ {
			partial := len(pass.report.Partial)
			complete, err := drawRow(index)
			if complete, err = l.window.isolateRefusedRow(pass, item, partial, complete, err); err != nil || !complete {
				return complete, err
			}
		}
	}
	return true, nil
}

func (l *Land) releaseCurrentUnitPart(part *spatialPart) {
	l.window.releaseCurrentPart(part)
}

func (w *Window) retireDrawLeaf(node nodeRef) {
	if silvestris.X2() && w.drawRunning && w.nativeIterating && w.nativeCallDepth > 0 &&
		w.privateSceneScope == nil && !w.residentRaster {
		s := scene{w: w}
		s.set(node, "set_visible", false)
		id := uint64(s.integer(node, "get_instance_id"))
		if s.err == nil && id != 0 {
			w.nativeRetirements = append(w.nativeRetirements, retiredDrawLeaf{w, id})
			return
		}
		if s.err == nil {
			s.err = errors.New("retiring draw node has no native instance ID")
		}
		w.drawFailure = errors.Join(w.drawFailure, s.err)
	}
	C.x5_scene_destroy(w.native, unsafe.Pointer(node))
}

type retiredDrawLeaf struct {
	window *Window
	id     uint64
}

func (leaf retiredDrawLeaf) finishNativeRetirement() error {

	s := scene{w: leaf.window}
	if node := s.objectByID(leaf.id); node != nil {
		return leaf.window.destroySceneNode(node)
	}
	return s.err
}

func (w *Window) releaseCurrentPart(part *spatialPart) {
	if part.currentGenerated != nil {
		part.currentGenerated.release()
	}
	if part.currentSkin != nil {
		part.currentSkin.release()
	}
	if part.currentParticle != nil {
		part.currentParticle.release()
	}
	if part.mesh != nil {
		C.x5_unit_mesh_drop(part.mesh)
	}
	if part.node != nil {
		w.retireDrawLeaf(part.node)
	}
	part.rigidPose.releaseRow()
	part.skinStream.release()
	*part = spatialPart{}
}

func (l *Land) bindCurrentUnitGeometry(pose *nap.Pose, shape *nap.RestShape, part *spatialPart, body *presentation.UnitCurrentBody, member presentation.UnitCurrentMember, plotSize float32) error {
	if shape.Coordinates != nap.ShapeModelLocal {
		return errors.New("software Unit receiver requires explicitly model-local streams")
	}
	if data := shape.CurrentGeometryData(); data == nil || data.Resident() != nil {
		return &nap.UnsupportedCurrent{Operation: "Unit CPU scratch cannot replace a native resident SOURCE allocation"}
	}
	if len(shape.Positions) != int(shape.Data.VertexCount) || len(shape.Normals) != len(shape.Positions) || len(shape.Data.UVSets) == 0 || len(shape.Data.UVSets[0]) != len(shape.Positions) {
		return errors.New("Unit CPU draw lacks complete reached POSITION/NORMAL/UV0")
	}
	world, err := pose.CurrentDrawTransform(shape.Object)
	if err != nil {
		return err
	}
	indices, same, valid := softwareIndices(part.indices, shape.Data.TriangleIndices, len(shape.Positions))
	if !valid {
		return errors.New("CURRENT Unit triangle addresses a missing vertex")
	}
	if part.mesh != nil && (len(part.points) != len(shape.Positions) || !same) {
		program := part.currentProgram
		l.releaseCurrentUnitPart(part)
		part.currentProgram = program
	}
	if len(part.points) != len(shape.Positions) {
		part.points = make([][3]float32, len(shape.Positions))
		part.normalSource = make([][3]float32, len(shape.Positions))
	}
	for index, point := range shape.Positions {
		part.points[index] = [3]float32{point.X, point.Z, -point.Y}
		for _, value := range part.points[index] {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				return errors.New("nonfinite CURRENT Unit position")
			}
		}
		normal := shape.Normals[index]
		input := [3]float64{float64(normal.X), float64(normal.Y), float64(normal.Z)}
		nonzero := false
		for row := range 3 {
			value := world[row*3]*input[0] + world[row*3+1]*input[1] + world[row*3+2]*input[2]
			if math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > math.MaxFloat32 {
				return errors.New("nonfinite CURRENT Unit world normal")
			}
			part.normalSource[index][row] = float32(value)
			nonzero = nonzero || float32(value) != 0
		}
		if !nonzero {
			return &nap.UnsupportedCurrent{Operation: "Unit named receiver reached a zero world normal"}
		}
	}
	part.indices, part.renderLayer, part.bodyClass = indices, plotUnitLayer, member.RenderClass
	part.recordUnitBlend(shape.Alpha)
	program := part.currentProgram
	if err := program.check(); err != nil {
		return err
	}
	if part.mesh == nil {

		drawShape := *shape
		texturing := *shape.Texturing
		texturing.Textures = slices.Clone(texturing.Textures)
		texturing.Textures[0].UVSet, texturing.Textures[0].Filter, texturing.Textures[0].Clamp = 0, 2, 3
		drawShape.Texturing = &texturing
		l.window.untrackedLightWrite("software Unit publication is outside the tracked CURRENT light bind")
		if err := l.createSpatialPartUnder(l.units.figureRoot, &drawShape, part, program.texture, program.code, 0); err != nil {
			return err
		}
	} else {
		var failure C.x5_win_error
		l.window.untrackedLightWrite("software Unit publication is outside the tracked CURRENT light bind")
		if C.x5_unit_mesh_deformed_update(part.mesh, (*C.float)(unsafe.Pointer(unsafe.SliceData(part.points))), (*C.float)(unsafe.Pointer(unsafe.SliceData(shape.Data.UVSets[0]))), nil, (*C.float)(unsafe.Pointer(unsafe.SliceData(part.normalSource))), nil, nil, nil, C.size_t(len(part.points)), &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
	}
	if !program.same(part) {
		return errors.New("Unit draw lost its actual retained Shader identity")
	}
	if err := l.publishCurrentUnitTransform(part, world, plotSize); err != nil {
		return err
	}
	primary, known := member.PrimaryColor.RGBA()
	if err := l.window.publishCurrentUnitMaterial(part, shape, body.UnitLight, primary, known); err != nil {
		return err
	}
	s := scene{w: l.window}
	s.set(part.node, "set_visible", true)
	part.visible = s.err == nil
	return s.err
}

func (l *Land) publishCurrentUnitTransform(part *spatialPart, world [12]float64, plotSize float32) error {
	return l.publishCurrentUnitTransformInView(part, world, plotSize, vec3{})
}

func (l *Land) publishCurrentUnitTransformInView(part *spatialPart, world [12]float64, plotSize float32, shift vec3) error {
	var root nodeRef
	if l.units != nil && part != nil && part.renderLayer == plotUnitLayer {
		root = l.units.figureRoot
	}
	return l.publishCurrentMapTransform(root, part, world, plotSize, shift)
}

func (l *Land) publishCurrentMapTransform(root nodeRef, part *spatialPart, world [12]float64, plotSize float32, shift vec3) error {
	matrix, err := currentMapDrawSpace(image.Pt(l.report.Width, l.report.Height), plotSize, shift).matrix(world)
	if err != nil {
		return err
	}
	return l.window.publishCurrentNativeTransform(part, matrix, root)
}

func (w *Window) publishCurrentUnitMaterial(part *spatialPart, shape *nap.RestShape, capture *nap.CurrentLightCapture, raw [4]float32, observed bool) error {
	return w.publishSkinMaterial(part, shape, capture, raw, observed, nap.CurrentSkinStageUnknown)
}

func (w *Window) publishSkinMaterial(part *spatialPart, shape *nap.RestShape, capture *nap.CurrentLightCapture, raw [4]float32, observed bool, sceneStage nap.CurrentSkinStageFamily) error {
	if err := w.check(); err != nil {
		return err
	}
	light, err := capture.Light()
	if err != nil {
		return err
	}
	if light.Kind != nap.DynamicDirectionalLight || !light.State.Value.Enabled || light.State.Value.Dimmer < 0 {
		return &nap.UnsupportedCurrent{Operation: "Unit named program reached an unqualified actual UnitLight bank"}
	}
	dimmer := light.State.Value.Dimmer
	if math.IsNaN(float64(dimmer)) || math.IsInf(float64(dimmer), 0) {
		return errors.New("nonfinite CURRENT UnitLight dimmer")
	}
	if shape.Material == nil {
		return errors.New("Unit named program lost actual MaterialDiffusealpha")
	}
	direction := light.State.Direction
	for _, v := range []nap.NIFVec3{direction, light.State.Value.Ambient, light.State.Value.Diffuse} {
		for _, f := range []float32{v.X, v.Y, v.Z} {
			if math.IsNaN(float64(f)) || math.IsInf(float64(f), 0) {
				return errors.New("nonfinite CURRENT UnitLight input")
			}
		}
	}
	if direction == (nap.NIFVec3{}) {
		return &nap.UnsupportedCurrent{Operation: "Unit named program reached a zero UnitLight direction"}
	}
	if part.currentLight == nil {
		part.currentLight = &currentRigidLight{}
	}

	reuse, err := part.currentLight.beginLight(light)
	if err != nil {
		return err
	}

	if sceneStage == nap.CurrentSkinStageUnknown && (part.currentProgram == nil || part.currentProgram.rawSkin == nil) {
		if err := w.InvalidateOrdinaryLighting(); err != nil {
			return err
		}
	}
	s := scene{w: w}

	old := part.currentLight.unit
	next := unitMaterialUniforms{material: part.material, program: part.currentProgram, direction: vec3(direction)}
	reuse = reuse && old.material == next.material && old.program == next.program
	if reuse {
		next.glossKnown, next.glossActive = old.glossKnown, old.glossActive
	}
	if !reuse || old.direction != next.direction {
		s.set(part.material, "set_shader_parameter", "unit_light_direction", next.direction)
	}
	lightVector := func(value nap.NIFVec3) (vec3, error) {
		result := vec3{value.X * dimmer, value.Y * dimmer, value.Z * dimmer}
		for _, word := range []float32{result.X, result.Y, result.Z} {
			if math.IsNaN(float64(word)) || math.IsInf(float64(word), 0) {
				return vec3{}, errors.New("CURRENT UnitLight dimmer product overflow")
			}
		}
		return result, nil
	}
	ambient, err := lightVector(light.State.Value.Ambient)
	if err != nil {
		return err
	}
	diffuse, err := lightVector(light.State.Value.Diffuse)
	if err != nil {
		return err
	}
	next.ambient, next.diffuse = ambient, diffuse
	if !reuse || old.ambient != ambient {
		s.set(part.material, "set_shader_parameter", "unit_light_ambient", ambient)
	}
	if !reuse || old.diffuse != diffuse {
		s.set(part.material, "set_shader_parameter", "unit_light_diffuse", diffuse)
	}
	if sceneStageTeam(sceneStage) || part.currentProgram != nil && part.currentProgram.team {
		if !observed {
			return errors.New("Unit named program lacks the reached raw primary RGB")
		}
		next.team = vec3{raw[0], raw[1], raw[2]}
		if !reuse || old.team != next.team {
			s.set(part.material, "set_shader_parameter", "unit_team_color", next.team)
		}
	}
	next.opacity = shape.Material.Alpha
	next.function, next.reference = currentUnitAlphaTestValues(shape.Alpha)
	if !reuse || old.opacity != next.opacity {
		s.set(part.material, "set_shader_parameter", "opacity", float64(next.opacity))
	}
	if !reuse || old.function != next.function || old.reference != next.reference {
		s.set(part.material, "set_shader_parameter", "unit_alpha_func", next.function)
		s.set(part.material, "set_shader_parameter", "unit_alpha_ref", next.reference)
	}
	if s.err != nil {
		return s.err
	}
	part.alpha = shape.Material.Alpha
	part.currentLight.unit = next
	part.currentLight.completeLight()
	return nil
}

func (l *Land) appendUnitNamedRigid(pass *currentUnitDrawPass, body *presentation.UnitCurrentBody, member presentation.UnitCurrentMember, view presentation.UnitCurrentView, pose *nap.Pose, shape *nap.RestShape, packet *packetFlagInputs, shift vec3, plotSize float32) (bool, error) {
	f := pass.figure
	key := currentUnitGeometry{view: view.View, source: view.Source, object: shape.Object, shadow: view.Shadow}
	selection, selected := shape.CurrentShaderSelection()
	if !selected || selection.Technique == nil {
		return false, errors.New("named rigid lost its selected technique")
	}
	data := shape.CurrentGeometryData()
	allocation, err := data.SourceAllocation()
	if err != nil {
		return parentDrawFailure(pass, fmt.Errorf("%s Geometry%d: %w", view.Source, shape.Object, err))
	}
	key.allocation, key.partition = allocation, -1
	var previous *currentUnitProgram
	if pass.reached < len(f.parts) && f.current.geometry[pass.reached] == key {
		previous = f.parts[pass.reached].currentProgram
	}
	var program *currentUnitProgram
	if isCurrentMechNonShader(selection.Technique) {
		program, err = l.window.selectCurrentMechNonShaderDrawProgram(view.Source, shape, previous)
	} else {
		program, err = l.window.selectCurrentFlagDrawProgram(view.Source, shape, previous)
	}
	if err != nil {
		return parentDrawFailure(pass, fmt.Errorf("%s Geometry%d: %w", view.Source, shape.Object, err))
	}
	if pass.reached == len(f.parts) {
		f.parts = append(f.parts, spatialPart{})
		f.current.geometry = append(f.current.geometry, key)
	} else if f.current.geometry[pass.reached] != key {
		l.releaseCurrentUnitPart(&f.parts[pass.reached])
		f.current.geometry[pass.reached] = key
	}
	part := &f.parts[pass.reached]
	if part.currentProgram != program {
		l.releaseCurrentUnitPart(part)
		part.currentProgram = program
	}
	if packet != nil {
		err = l.bindUnitPacketFlag(packet, shape, part, program, int32(member.RenderClass), plotSize, shift)
	} else {
		err = l.currentDrawContext(plotSize, shift).bindCurrentNamedRigid(view.Tree, pose, shape, part, program, int32(member.RenderClass))
	}
	if err != nil {
		return parentDrawFailure(pass, fmt.Errorf("%s Geometry%d: %w", view.Source, shape.Object, err))
	}
	if program.mechFixed != nil {
		err = l.publishCurrentMechNonShaderMaterial(pose, shape, part, program, &pass.report, view.ShaderParameters)
		program = part.currentProgram
	} else if packet != nil {
		err = l.window.publishCurrentFlagMaterialOperands(packet, nil, shape, part, program, body.UnitLight, nil)
	} else {
		err = l.window.publishCurrentFlagMaterial(view.Tree, pose, shape, part, program, body.UnitLight, view.ShaderGlobals)
	}
	if err != nil {
		return parentDrawFailure(pass, fmt.Errorf("%s Geometry%d: %w", view.Source, shape.Object, err))
	}
	s := scene{w: l.window}
	part.recordUnitBlend(shape.Alpha)
	s.set(part.node, "set_visible", true)
	part.visible = s.err == nil
	if s.err != nil {
		return false, s.err
	}
	triangles := len(shape.Data.TriangleIndices) / 3
	if pass.attempt != nil && pass.attempt.capturePalettes {
		pass.attempt.recordGeometry(UnitGeometrySample{
			Source: view.Source, ViewRoot: view.View.Root, Shape: shape.Object, Partition: -1,
			Rigid: true, Shadow: view.Shadow, Vertices: int(shape.Data.VertexCount), Triangles: triangles,
			Path: member.Path, Time: member.Time, PoseTime: member.PoseTime,
		})
	}
	pass.reached++
	pass.report.Shapes++
	pass.report.Triangles += triangles
	if program.texture.ref != nil {
		pass.report.Textures = append(pass.report.Textures, program.texture.info)
	}
	l.report.UnitPoseSamples++
	return true, nil
}
