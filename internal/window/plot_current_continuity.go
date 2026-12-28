//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
)

func (l *Land) sharesFigureWorld(previous *Land) bool {
	owner := l.plotPublications
	if owner == nil || owner != previous.plotPublications || owner.incarnation == 0 ||
		owner.window != l.window || owner.window != previous.window ||
		l.unitFrameIncarnation != owner.incarnation || previous.unitFrameIncarnation != owner.incarnation ||
		l.mapped == nil || previous.mapped == nil || l.capture != nil || previous.capture != nil ||
		l.report.WrapX != previous.report.WrapX || l.report.WrapY != previous.report.WrapY {
		return false
	}
	_, current := owner.lands[l]
	_, prior := owner.lands[previous]
	return current && prior
}

func (l *Land) canRetainFigures(previous *Land) bool {
	a, b := previous.report, l.report
	return a.Width == b.Width && a.Height == b.Height &&
		(a.Player == b.Player && a.Team == b.Team || l.sharesFigureWorld(previous))
}

func (l *Land) refusePlotExecutionRecreation(previous *Land) error {
	if err := l.plotContinuationError(); err != nil {
		return err
	}
	if previous == nil || previous.units == nil || l.source == nil {
		return nil
	}
	owner := l.plotPublications
	if owner == nil || owner != previous.plotPublications {
		return nil
	}
	if owner.incarnation == 0 || owner.window != l.window || owner.window != previous.window {
		return l.failPlotContinuation(errors.New("Plot execution transfer lost its actual WORLD owner"))
	}

	for body := range l.source.PlotOwnerIdentities() {
		if body.Current == nil {
			continue
		}
		nodes := previous.units.plotOwners[placedModelOwner{serial: body.Serial}]
		if nodes == nil || nodes.current == nil || nodes.current.released {
			continue
		}
		current := nodes.current

		return l.failPlotContinuation(fmt.Errorf("Plot %d generation %d cannot recreate its live CURRENT after refused viewport transfer (requested generation %d)",
			body.Serial, current.publicationKey.generation, body.Generation))
	}
	return nil
}
