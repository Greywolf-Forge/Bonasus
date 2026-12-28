//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"os"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type refusedShape struct {
	source, reason string
	object         int
}

func (w *Window) isolateRefusedShape(item nap.CurrentDrawObject, err error) error {
	if err == nil || w.failurePolicy != Degrade || !currentRefusal(err) {
		return err
	}
	w.reportOmittedShape(item.Source, item.Object, err.Error())
	return nil
}

func (w *Window) reportOmittedShape(source string, object int, reason string) {
	key := refusedShape{source, reason, object}
	if _, seen := w.refusedShapes[key]; seen {
		return
	}
	if w.refusedShapes == nil {
		w.refusedShapes = make(map[refusedShape]struct{})
	}
	w.refusedShapes[key] = struct{}{}
	fmt.Fprintf(os.Stderr, "Shape %d of %s is not drawn: %s\n", object, source, reason)
}

func (w *Window) isolateRefusedRow(pass *currentUnitDrawPass, item nap.CurrentDrawObject, partial int, complete bool, err error) (bool, error) {
	if w.failurePolicy != Degrade || complete && err == nil {
		return complete, err
	}
	reason := err
	if err == nil {
		if len(pass.report.Partial) <= partial {
			return complete, nil
		}
		reason = &nap.UnsupportedCurrent{Operation: pass.report.Partial[len(pass.report.Partial)-1]}
	}
	if left := w.isolateRefusedShape(item, reason); left != nil {
		return complete, left
	}
	pass.report.Partial, pass.admission = pass.report.Partial[:partial], nil
	return true, nil
}

func currentRefusal(err error) bool { return nap.IsRefusal(err) }

func packetRowItem(packet *presentation.OrdinaryRenderPacket, index int) nap.CurrentDrawObject {
	rigid, skin, named := packet.OrderedRow(index)
	switch {
	case rigid != nil:
		return rigid.Occurrence()
	case skin != nil:
		return skin.Occurrence()
	case named != nil:
		return named.Occurrence()
	}
	if row := packet.ParticleRow(index); row != nil {
		return row.Occurrence()
	}
	if row := packet.LegacyParticleRow(index); row != nil {
		return row.Occurrence()
	}
	if row := packet.NamedRigidRow(index); row != nil {
		return row.Occurrence()
	}
	return nap.CurrentDrawObject{Source: packet.Source(), Object: index}
}

func (w *Window) isolateRefusedSegment(pass *currentUnitDrawPass) bool {
	partial := pass.report.Partial
	if w.failurePolicy != Degrade || len(partial) == 0 {
		return false
	}
	reason := &nap.UnsupportedCurrent{Operation: partial[len(partial)-1]}
	return w.isolateRefusedShape(nap.CurrentDrawObject{Source: "the figure", Object: -1}, reason) == nil
}
