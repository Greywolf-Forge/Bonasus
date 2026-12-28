//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/presentationdiag"
	"errors"
	"fmt"
)

func (h *services) plotOrdinaryEffectIsolation(q plotEffectQueries) *ordinaryEffectIsolation {
	journal := h.presentationDiagnostics
	if journal == nil || journal.Policy() != presentationdiag.Degrade {
		return nil
	}
	body := q.body
	if body == nil {
		return nil
	}
	serial, generation, epoch := body.Serial, body.Generation, h.render.epoch
	frame := h.unitFrame.activeFrame
	check := func() error {
		if h.presentationDiagnostics != journal || q.host != h || q.body != body || body.Serial != serial || body.Generation != generation || h.render.epoch != epoch || h.unitFrame.activeFrame != frame {
			return errors.New("Plot EFFECT diagnostic refusal changed its entered owner or frame")
		}
		return q.check()
	}
	return &ordinaryEffectIsolation{check: check, observe: func(refusal ordinaryEffectPreparationRefusal) error {

		return h.observePlotOrdinaryRefusal(presentationdiag.Owner{Kind: "Plot", Incarnation: epoch, Serial: serial, Generation: generation, Member: -1}, presentationdiag.Point{Known: true, X: body.At.X, Y: body.At.Y}, refusal)
	}}
}

func (h *services) observePlotOrdinaryRefusal(owner presentationdiag.Owner, plot presentationdiag.Point, refusal ordinaryEffectPreparationRefusal) error {
	if h.presentationDiagnostics == nil || h.presentationDiagnostics.Policy() != presentationdiag.Degrade {
		return errors.New("ordinary isolation lost its Degrade journal")
	}
	info := refusal.preparation
	event := presentationdiag.Event{
		Family: "particle_modifier_update", Operation: info.Operation, Source: info.Path, AssetSHA256: info.Reference.SHA256,
		ObjectKnown: true, Object: uint32(info.Record), Controller: info.Receiver,
		Callsite: "session.plotOrdinaryEffectIsolation", Owner: owner, Plot: plot,
		Prefix:    fmt.Sprintf("%s; EffectInfo=%d; no acquisition output; actual empty ordinary model destructor completed before append", info.Prefix, refusal.id),
		Isolation: "omit only the retired unpublished ordinary effect; retain the entered Plot Actor and effect vector", Action: presentationdiag.Isolated, Cause: info.Cause,
	}
	if frame := h.unitFrame.activeFrame; frame != nil && frame.Incarnation == owner.Incarnation {
		event.At.FrameKnown, event.At.Frame = true, frame.Ordinal
	}
	return h.presentationDiagnostics.Observe(event)
}
