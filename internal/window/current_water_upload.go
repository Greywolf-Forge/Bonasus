//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"time"

	"bonasusx5/internal/presentation"
)

type waterUpload struct {
	full   *fullWaterMaterial
	roles  [2]currentWaterRolePacket
	next   int
	cursor waterRoleCursor
}

type waterRoleCursor struct {
	image, draw int
	passes      map[*currentUnitFigure]*currentUnitDrawPass
}

type waterRoleSlice struct {
	*waterRoleCursor
	job    *currentUnitSubmission
	prefix *currentWaterRolePacket
	until  time.Time
}

func (c *waterRoleCursor) suspend(image, draw int, passes map[*currentUnitFigure]*currentUnitDrawPass) {
	c.image, c.draw, c.passes = image, draw, passes
	for _, p := range passes {

		*p = currentUnitDrawPass{
			figure: p.figure, target: p.target, frame: p.frame, reached: p.reached, report: p.report,
			context: currentDrawContext{waterPlot: p.context.waterPlot},
		}
	}
}

func (c *waterRoleCursor) resume(packet *currentWaterRolePacket, context currentDrawContext) error {
	if c.image < 0 || c.image >= len(packet.selection.Images) || c.draw < 0 ||
		c.draw >= len(packet.selection.Images[c.image].Draws) || len(packet.imageRanges) != len(packet.selection.Images) {
		return errors.New("Water preparation lost its caster position")
	}
	scene := &packet.target.scene
	for figure, pass := range c.passes {
		if figure == nil || pass == nil {
			return errors.New("Water preparation lost its caster")
		}
		draw := pass.target
		if pass.figure == nil || pass.figure.current != figure || pass.frame != packet.publication.Frame.Ordinal ||
			draw == nil || draw.retiring || draw.figure != figure || draw.target != scene || draw.borrow != context.target ||
			scene.draws[figure] != draw || figure.targets[scene] != draw || pass.reached < 0 || pass.reached > len(draw.parts) ||
			len(draw.parts) != len(draw.geometry) {
			return errors.New("Water preparation lost its target execution")
		}
	}

	for _, pass := range c.passes {
		context.waterPlot = pass.context.waterPlot
		pass.context = context
		pass.sourceCapture = context.window.captureCurrentSourcePart
	}
	return nil
}

func (l *Land) canStageWater(pub *presentation.UnitFramePublication) bool {
	return l.fullWater != nil && pub.Water != nil && pub.Reflection != nil && pub.Refraction != nil &&
		l.fullWater.cold == nil && !l.window.normalCallbackV2
}

func (l *Land) newWaterUpload(pub *presentation.UnitFramePublication) *waterUpload {
	if !l.canStageWater(pub) {
		return nil
	}
	return &waterUpload{full: l.fullWater}
}

func (u *waterUpload) done() bool { return u.next == len(u.roles) }

func (u *waterUpload) step(l *Land, job *currentUnitSubmission, until time.Time) error {
	w := l.window
	if u == nil || u.done() || l.fullWater != u.full || u.full.cold != nil || !w.drawRunning || !w.residentRaster ||
		w.drawFrame.Begun == 0 || w.drawFrame.Begun != w.drawFrame.Completed+1 || !job.posed || w.recordPosePages {
		return errors.New("Water preparation outside a hidden Unit draw")
	}
	pub := job.publication
	viewer, team := l.source.Fog().Perspective()
	g := l.waterClock.grid
	pair, _, err := selectedWaterInputs(pub, g.WaterElevation(), g.PlotSize(), l.source.Fog().Size(), l.source.GridMode(), viewer, team)
	if err != nil {
		return err
	}
	i := u.next
	stage := waterRoleSlice{&u.cursor, job, &u.roles[i], until}
	p, err := l.lowerCurrentWaterRoleForFrame(pub, pair[i], &u.full.targets[i], nil, &stage)
	if err != nil {
		return err
	}
	if err = w.retireSourceRendererGroupHold(p.hold); err != nil {
		return err
	}
	p.hold = nil
	u.roles[i] = p
	if p.filteredFor == nil {
		if u.cursor.passes == nil {
			return errors.New("Water preparation returned an incomplete role without a cursor")
		}
		return nil
	}
	u.cursor = waterRoleCursor{}
	u.next++
	return nil
}

func (u *waterUpload) acquire(l *Land, pub *presentation.UnitFramePublication, s *presentation.WaterSelection, t *waterTarget, frame *SourceFrameV2, i int) (currentWaterRolePacket, error) {
	var zero currentWaterRolePacket
	if frame != nil || !u.done() || i < 0 || i >= len(u.roles) || u.full != l.fullWater || l.appliedUnits.publication != pub || l.unitFrameOrdinal != pub.Frame.Ordinal ||
		l.unitFrameIncarnation != pub.Frame.Incarnation || l.window.residentRaster || t != &u.full.targets[i] {
		return zero, errors.New("Water preparation changed owner before DRAW")
	}
	p := u.roles[i]
	if p.publication != pub || p.filteredFor != u.full || p.selection != s || p.target != t || p.hold != nil || p.early != nil {
		return zero, errors.New("Water preparation lost its actual filtered role")
	}
	if _, err := l.waterRoleContext(pub, s, t, nil); err != nil {
		return zero, err
	}
	live, err := l.window.observeWaterGroup(t)
	if err != nil {
		return zero, err
	}
	if live != p.group || live.selected || live.normalMode != 0 {
		return zero, errors.New("Water preparation lost its idle physical image")
	}
	p.hold, err = retainSourceRendererGroup(t)
	if err != nil {
		return zero, err
	}
	u.roles[i] = zero
	return p, nil
}

func (x *UnitUpload) ApplyWater(l *Land, publication *presentation.UnitFramePublication) (bool, error) {
	if l != x.land || !x.prepared || x.job != nil {
		return false, errors.New("Water draw without its committed Unit upload")
	}
	return l.applyCurrentWaterUV(publication, nil, x.water)
}
