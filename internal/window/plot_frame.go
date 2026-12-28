//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"errors"
)

type plotDrawOccurrence struct {
	part    terrain.PlotEntityPart
	view    presentation.WorldFrame
	visible bool
}

func (n *plotNodes) retainSourceDraw(frame uint64, part terrain.PlotEntityPart, view presentation.WorldFrame, visible bool) {
	if n.sourceDrawOrdinal != frame {
		n.sourceDraws = n.sourceDraws[:0]
		n.sourceDrawOrdinal = frame
	}
	n.sourceDraws = append(n.sourceDraws, plotDrawOccurrence{part: part, view: view, visible: visible})
	if n.current != nil {
		n.current.drawPrepared = false
	}
}

func (n *plotNodes) sourceDrawVisible(frame uint64, part terrain.PlotEntityPart) bool {
	if n.sourceDrawOrdinal != frame {
		return false
	}
	for _, draw := range n.sourceDraws {
		if draw.part == part && draw.visible {
			return true
		}
	}
	return false
}

func (l *Land) BeginCurrentPlotFrame(expected *terrain.Surface, incarnation uint32, ordinal uint64, camera presentation.WorldFrame) error {
	if l == nil || l.root == nil || l.units == nil || l.plotCPU != nil {
		return errors.New("Plot BEGIN has no actual Land")
	}
	if err := l.window.check(); err != nil {
		return err
	}
	if err := l.plotContinuationError(); err != nil {
		return err
	}
	owner := l.plotPublications
	if expected == nil || l.source != expected || owner == nil || owner.window != l.window ||
		owner.poseDomain != PlotPoseSource || incarnation == 0 || owner.incarnation != incarnation ||
		l.unitFrameIncarnation != incarnation || ordinal == 0 || ordinal <= l.plotFrameOrdinal || l.window.drawRunning {
		return errors.New("Plot BEGIN differs from its actual suspended Engine frame")
	}
	if _, ok := owner.lands[l]; !ok {
		return errors.New("Plot BEGIN Land is detached")
	}
	l.plotFrameOrdinal = ordinal
	l.plotFrameCamera = camera
	l.plotFrameCameraBound = false
	l.plotFramePublication = nil
	return nil
}

func (l *Land) applyPlotFrameOperation(expected *terrain.Surface, q terrain.PlotPoseRequest) (err error) {
	if l == nil || l.root == nil {
		return errors.New("Plot frame operation has no actual Land")
	}
	if err = l.window.check(); err != nil {
		return err
	}
	if l.window.drawRunning {
		return errors.New("Plot frame operation during DRAW")
	}
	return l.applyPlotCPU(expected, q)
}

type PlotFrameCPU struct {
	land        *Land
	incarnation uint32
	ordinal     uint64
}

func (l *Land) BorrowPlotFrameCPU(surface *terrain.Surface, frame presentation.UnitFrame) (*PlotFrameCPU, error) {
	if l == nil || l.window == nil {
		return nil, errors.New("missing Plot frame owner")
	}
	if err := l.window.check(); err != nil {
		return nil, err
	}
	if l.plotCPU != nil || surface == nil || surface != l.source || l.window.drawRunning || !l.plotFrameCameraBound ||
		l.plotFrameCamera != frame.Camera || l.plotFramePublication != nil ||
		frame.Incarnation != l.unitFrameIncarnation || frame.Ordinal == 0 || frame.Ordinal != l.plotFrameOrdinal {
		return nil, errors.New("Plot CPU loan differs from the bound camera frame")
	}
	l.plotCPU = &PlotFrameCPU{l, frame.Incarnation, frame.Ordinal}
	return l.plotCPU, nil
}

func (b *PlotFrameCPU) Release() {
	if b != nil && b.land != nil && b.land.plotCPU == b {
		b.land.plotCPU = nil
		*b = PlotFrameCPU{}
	}
}

func (b *PlotFrameCPU) ApplyShaderGlobal(incarnation uint32, ordinal uint64, q nap.CurrentShaderGlobalRequest) (bool, error) {
	if b == nil || b.land == nil || b.land.plotCPU != b || b.incarnation != incarnation || b.ordinal != ordinal ||
		b.land.unitFrameIncarnation != incarnation || b.land.plotFrameOrdinal != ordinal || !q.FrameOperation() {
		return false, errors.New("shader GLOBAL outside the borrowed Engine frame")
	}
	return q.Apply()
}

func (b *PlotFrameCPU) Apply(expected *terrain.Surface, q terrain.PlotPoseRequest) error {
	if b == nil || b.land == nil || q.Incarnation != b.incarnation || b.land.plotCPU != b ||
		b.land.root == nil || b.land.plotFrameOrdinal != b.ordinal ||
		(q.FrameOrdinal != 0 && q.FrameOrdinal != b.ordinal) || !q.ValidShape() {
		return errors.New("Plot CPU operation outside the borrowed Engine frame")
	}
	if q.Phase == terrain.PlotPoseBase {
		return b.land.advancePlotPose(expected, q)
	}
	if !q.FrameOperation() || q.FrameOrdinal != b.ordinal {
		return errors.New("invalid borrowed Plot frame operation")
	}
	return b.land.applyPlotCPU(expected, q)
}

func (l *Land) applyPlotCPU(expected *terrain.Surface, q terrain.PlotPoseRequest) (err error) {
	if err = l.plotContinuationError(); err != nil {
		return err
	}
	owner := l.plotPublications
	if expected == nil || l.source != expected || owner == nil || owner.window != l.window ||
		owner.poseDomain != PlotPoseSource || q.Incarnation == 0 || owner.incarnation != q.Incarnation ||
		l.unitFrameIncarnation != q.Incarnation || q.FrameOrdinal == 0 || q.FrameOrdinal != l.plotFrameOrdinal ||
		q.Serial == 0 || !q.FrameOperation() || !q.ValidShape() || l.units == nil {
		return errors.New("Plot frame operation lost its exact BEGIN")
	}
	if _, ok := owner.lands[l]; !ok {
		return errors.New("Plot frame operation Land is detached")
	}
	if retired, ok := owner.retiredThrough[q.Serial]; ok && q.Generation <= retired {
		return errors.New("Plot frame operation targets a withdrawn publication")
	}
	n := l.units.plotOwners[placedModelOwner{serial: q.Serial}]
	if n == nil || n.generation != q.Generation || n.parent == nil || n.ground == nil || n.parent == n.ground {
		return errors.New("Plot frame operation lost its physical Parent/Ground")
	}
	c := n.current
	if q.Publication == nil {
		if c != nil || len(n.models) != 0 || len(n.assets) != 0 || n.departure != nil || q.Phase == terrain.PlotReadRootWorld {
			return errors.New("Plot empty operation did not observe a physical empty reset")
		}
	} else {
		key := plotActorPublicationKey{q.Serial, q.Generation}
		if c == nil || c.released || c.source != q.Publication || c.publicationKey != key ||
			c.parent == nil || c.parentExecution == nil || c.ground == nil || c.groundExecution == nil {
			return errors.New("Plot frame operation differs from its materialized execution")
		}
		prior := 0
		if history := owner.actorHistory[key]; history != nil {
			if history.publication != q.Publication {
				return errors.New("Plot frame operation changed graph history owner")
			}
			prior = len(history.changes)
		}
		if c.actorChanges != prior {
			return errors.New("Plot frame operation lacks its full acknowledged graph history")
		}
	}
	defer func() { err = l.failPlotContinuation(err) }()
	switch q.Phase {
	case terrain.PlotSelectFrozen:

		n.parentFlags, n.groundFlags = q.ParentFlags, q.GroundFlags
		n.frozen = q.Frozen
		if c != nil {
			c.drawPrepared = false
			if err = q.Publication.SelectFrozen(c.parent, c.parentExecution, q.Frozen); err != nil {
				return err
			}
		}
	case terrain.PlotReadRootWorld:
		var point [3]float32
		if q.Part == terrain.PlotParentEntityBody {
			point, err = c.parentExecution.RootWorldTranslation(q.Publication.Parent, c.parent)
		} else {
			point, err = c.groundExecution.RootWorldTranslation(q.Publication.Ground, c.ground)
		}
		if err != nil {
			return err
		}
		q.Result.RootWorld, q.Result.Completed = point, true
	case terrain.PlotCaptureWater:

		draw, e := l.window.captureWaterPlot(n, q.Water.Scope)
		if e != nil {
			return e
		}
		*q.Water.Result = draw
	case terrain.PlotPrepareDraw:
		n.parentFlags, n.groundFlags = q.ParentFlags, q.GroundFlags
		if q.Part == terrain.PlotParentEntityBody {
			drawable, e := n.prepareParentDraw(*q.DrawView)
			if e != nil {
				return e
			}
			n.retainSourceDraw(q.FrameOrdinal, q.Part, *q.DrawView, drawable)
		} else {
			visible := l.worldMask.Shows(presentation.RenderPlotBuilder) && n.groundFlags&0x20 != 0 && n.groundFlags&0x40 == 0
			if c != nil && visible {
				if err = c.ground.PrepareDrawFor(c.ground.Root(), nap.OrdinaryCurrentCullCamera(q.DrawView.CurrentShaderDrawCamera())); err != nil {
					return err
				}
			}
			n.retainSourceDraw(q.FrameOrdinal, q.Part, *q.DrawView, visible)
		}
	default:
		return errors.New("Plot frame operation has no reached leaf")
	}
	return nil
}

func (n *plotNodes) prepareParentDraw(camera presentation.WorldFrame) (bool, error) {
	c := n.current
	if c == nil {
		return false, nil
	}
	bound, err := c.parent.Bound(c.parent.Root())
	if err != nil {
		return false, err
	}
	drawable := n.revealed && camera.IntersectsSphere([3]float64{float64(bound.Center[0]), float64(bound.Center[1]), float64(bound.Center[2])}, float64(bound.Radius))
	if drawable {
		if err = c.parent.PrepareDrawFor(c.parent.Root(), nap.OrdinaryCurrentCullCamera(camera.CurrentShaderDrawCamera())); err != nil {
			return false, err
		}
	}
	return drawable, nil
}
