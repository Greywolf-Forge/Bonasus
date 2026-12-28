//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"time"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/silvestris"
)

const spareUnitLayer = 64

type unitDrawStorage struct {
	parts       []spatialPart
	geometry    []currentUnitGeometry
	hiddenSince uint64
}

func (f *spatialFigure) rotateDraw() {
	c := f.current
	if c == nil {
		return
	}
	if c.spare == nil {
		if len(f.parts) == 0 {
			return
		}
		c.spare = &unitDrawStorage{}
	}
	s := c.spare
	f.parts, s.parts = s.parts, f.parts
	c.geometry, s.geometry = s.geometry, c.geometry
	c.hiddenSince, s.hiddenSince = s.hiddenSince, c.hiddenSince
}

func (c *currentUnitFigure) dropSpare(w *Window, detach bool) {
	if s := c.spare; s != nil {
		c.spare = nil
		f := spatialFigure{parts: s.parts}
		f.release(w, detach)
	}
}

type unitDrawBuffers struct {
	cost  time.Duration
	back  bool
	pages skinBatchScene
}

func (b *unitDrawBuffers) rotate(u *unitScene) {
	for k, f := range u.figures {
		if !k.ordinaryEffect() {
			f.rotateDraw()
		}
	}
	for _, flag := range u.flags {
		flag.body.rotateDraw()
	}
	b.pages, u.skinGroups = u.skinGroups, b.pages
	b.back = !b.back
	u.pan.previous = true
}

func (b *unitDrawBuffers) mask(mask int) int {
	if b.back && mask&plotUnitLayer != 0 {
		return mask&^plotUnitLayer | spareUnitLayer
	}
	return mask
}

func (w *Window) unitLayer(layer int) int {
	if w.backUnitLayer && layer == plotUnitLayer {
		return spareUnitLayer
	}
	return layer
}

type UploadTiming struct {
	StartNS, EmitNS, FinishNS, BatchesNS, PosesNS, WaterNS int64 `json:",omitempty"`
}

func (t UploadTiming) Work() time.Duration {
	return time.Duration(t.StartNS + t.EmitNS + t.FinishNS + t.BatchesNS + t.PosesNS + t.WaterNS)
}
func (x *UnitUpload) Timing() UploadTiming { return x.timing }

type UnitUpload struct {
	timing      UploadTiming
	land        *Land
	job         *currentUnitSubmission
	travel      [2]float64
	zoomBase    *presentation.WorldFrame
	zoomElapsed time.Duration
	water       *waterUpload
	prepared    bool
}

func (l *Land) stageHeavyUnits() bool {
	return l != nil && l.units != nil && l.window != nil && l.window.uncappedMotion && silvestris.GPU() &&
		l.units.buffers.cost >= 8*time.Millisecond
}

func (l *Land) OpenUnitUpload(previous presentation.UnitFrame, publication *presentation.UnitFramePublication, idle []UnitFigureReport, observe bool, expected *[3]float32) *UnitUpload {
	if !l.stageHeavyUnits() || l.units.pan.blocked || l.units.pan.previous ||
		publication == nil || len(publication.Draws) == 0 || l.capture != nil || l.source == nil ||
		previous.Ordinal != l.unitFrameOrdinal || previous.Incarnation != l.unitFrameIncarnation || l.window.mappedLand != l ||
		l.plotFramePublication != publication || !l.HasBoundCamera(publication.Frame.Ordinal) {
		return nil
	}
	frame := publication.Frame
	f, ok := l.physicalMainFrame()
	if !ok || *f != frame.Camera || f.Orthographic || f.FlightMouse || f.Width != previous.Camera.Width || f.Height != previous.Camera.Height {
		return nil
	}

	travel := recentCameraPan(previous, frame, expected)
	var zoomBase *presentation.WorldFrame
	if recentZoom(previous, frame) {
		zoomBase = &previous.Camera
		travel = [2]float64{}
	} else if travel == ([2]float64{}) && (frame.Camera != previous.Camera || previous.Ordinal+1 != frame.Ordinal ||
		frame.Incarnation != previous.Incarnation || previous.PlotSize != frame.PlotSize || frame.CaptureWorld || frame.RenderInterfaceOnly || previous.CaptureWorld || previous.RenderInterfaceOnly) {
		return nil
	}
	if _, _, ok := l.units.roster.match(publication); !ok {
		return nil
	}

	for i := range publication.Draws {
		if publication.Draws[i].Effect != nil {
			return nil
		}
	}
	for k, f := range l.units.figures {
		if (k.ordinaryEffect() || f.current == nil) && len(f.parts) != 0 {
			return nil
		}
	}
	return &UnitUpload{land: l, job: l.newUnitSubmission(idle, publication, observe, false), travel: travel, zoomBase: zoomBase}
}

func (x *UnitUpload) CameraTranslation() [2]float64 { return x.travel }

func (x *UnitUpload) Step(budget time.Duration, zoom *ResidentZoom, sample func(time.Time) ([2]float64, error)) (done, closed bool, err error) {
	w := x.land.window
	if sample == nil || x.job == nil || x.prepared || budget <= 0 || w.residentWork != nil {
		return false, false, errors.New("invalid Main Unit upload slice")
	}
	w.residentWork = func() error { return x.prepare(budget, zoom, sample) }
	defer func() { w.residentWork = nil }()
	closed, err = w.StepResident()
	if !closed && err == nil && w.residentWork != nil {
		err = errors.New("missing Main Unit upload callback")
	}
	return x.prepared, closed, err
}

func (x *UnitUpload) prepare(budget time.Duration, zoom *ResidentZoom, sample func(time.Time) ([2]float64, error)) error {
	job, l := x.job, x.land
	w := l.window
	start := time.Now()
	x.timing = UploadTiming{}
	if !job.borrowed {
		if err := l.ApplyCurrentPlotDraw(); err != nil {
			return err
		}
	}
	if err := w.beginWorldOutput(); err != nil {
		return err
	}
	defer w.endWorldOutput()
	if !job.borrowed {
		ready, err := job.start(l, true)
		if err != nil {
			return err
		}
		if !ready {
			return errors.New("Main Unit upload lost its admitted publication")
		}
	}
	mark := time.Now()
	x.timing.StartNS = mark.Sub(start).Nanoseconds()
	until := start.Add(budget)
	resumeWater := job.posed
	if resumeWater && x.water == nil {
		return errors.New("Main Unit upload lost its Water continuation")
	}
	if !job.posed {
		w.backUnitLayer = l.units.buffers.back
		defer func() { w.backUnitLayer = false }()
		job.until = until

		for {
			var elapsed *int64
			var err error
			switch {
			case !job.done:
				elapsed = &x.timing.EmitNS
				err = job.emit(l)
			case job.open:
				elapsed = &x.timing.FinishNS
				err = job.finish(l)
			case !job.batched:
				elapsed = &x.timing.BatchesNS
				err = job.batches(l)
			default:
				elapsed = &x.timing.PosesNS
				err = job.preparePoses(l)
			}
			end := time.Now()
			*elapsed = end.Sub(mark).Nanoseconds()
			mark = end
			if err != nil {
				return err
			}
			if job.posed {
				x.water = l.newWaterUpload(job.publication)
				x.prepared = x.water == nil
				break
			}
			if !job.done || end.Sub(start) >= budget/2 {
				break
			}
		}
		w.backUnitLayer = false
	}

	for x.water != nil && !x.prepared && (resumeWater || until.Sub(mark) >= 2*time.Millisecond) {
		resumeWater = false
		role := x.water.next
		if err := x.water.step(l, job, until); err != nil {
			return err
		}
		end := time.Now()
		x.timing.WaterNS += end.Sub(mark).Nanoseconds()
		mark = end
		x.prepared = x.water.done()
		if role == x.water.next {
			break
		}
	}
	job.sliced += time.Since(start)
	job.until = time.Time{}
	now := time.Now()
	shown, err := sample(now)
	if err != nil {
		return err
	}
	if x.zoomBase != nil {
		return x.zoomUploadingView(zoom, now)
	}

	return l.panUploadingView(job.publication.Frame, shown, x.travel)
}

func (x *UnitUpload) Commit(l *Land, publication *presentation.UnitFramePublication) ([]UnitFigureReport, bool, error) {
	job := x.job
	if job == nil || !x.prepared || l != x.land || job.publication != publication || !job.borrowed {
		return nil, false, errors.New("Main Unit upload changed before publication")
	}
	if err := l.applyUnitCameraFrame(publication.Frame.Camera); err != nil {
		return nil, false, err
	}
	l.units.pan.previous = false
	rows, applied, err := job.commit(l)
	if !job.borrowed {
		x.job = nil
	}
	return rows, applied, err
}

func (x *UnitUpload) Abort() error {
	if x == nil || x.job == nil {
		return nil
	}
	job := x.job
	x.job = nil
	return job.close(x.land, false, nil)
}
