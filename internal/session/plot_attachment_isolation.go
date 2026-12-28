//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentationdiag"
	"bonasusx5/internal/terrain"
)

func (h *services) bindPlotAttachmentIsolation(host *nap.CurrentAttachServices, b *entityBinding) {
	if h.presentationDiagnostics != nil && host != nil && b != nil && b.PlotBody != nil {
		host.IsolatePreparationRefusal = h.plotAttachmentIsolation(b, b.PlotBody)
	}
}

func (h *services) plotAttachmentIsolation(b *entityBinding, body *terrain.PlotBody) func(nap.CurrentAttachPreparationRefusal) (bool, error) {
	o := plotFallbackBorrow{registry: &h.entities, binding: b, body: body,
		layout: body.Preparing, current: b.plotCurrent, request: body.RegionRequest, reply: b.plotReply}
	serial, generation, epoch := body.Serial, body.Generation, h.render.epoch
	return func(refusal nap.CurrentAttachPreparationRefusal) (bool, error) {
		if h.presentationDiagnostics == nil || b.PlotBody != body || body.Serial != serial ||
			body.Generation != generation || h.render.epoch != epoch {
			return false, nil
		}
		if err := o.check(); err != nil {
			return false, err
		}

		member := -1
		for _, part := range []terrain.PlotEntityPart{terrain.PlotParentEntityBody, terrain.PlotGroundEntityBody} {
			ref, err := b.plotCurrent.EntityRoot(part)
			if err != nil {
				return false, err
			}
			tree, root, err := ref.Resolve()
			if err != nil {
				return false, err
			}
			if tree == refusal.Tree && root == refusal.Body {
				member = int(part)
				break
			}
		}
		if member < 0 {
			return false, errors.New("Plot ATTACH diagnostic refusal belongs to another physical Entity body")
		}
		info := refusal.Preparation
		event := presentationdiag.Event{
			Family: "particle_modifier_update", Operation: info.Operation,
			Source: info.Path, AssetSHA256: info.Reference.SHA256,
			ObjectKnown: true, Object: uint32(info.Record), Controller: info.Receiver,
			Callsite: "session.bindPlotAttachmentIsolation",
			Owner: presentationdiag.Owner{Kind: "Plot", Incarnation: h.render.epoch,
				Serial: body.Serial, Generation: body.Generation, Member: member},
			Plot:      presentationdiag.Point{Known: true, X: body.At.X, Y: body.At.Y},
			Prefix:    fmt.Sprintf("%s; metadata ATTACH body=%d target=%d info=%d token=%q; no acquisition output or child attachment", info.Prefix, refusal.Body, refusal.Target, refusal.Info.ID, refusal.Token),
			Isolation: "STRICT retains the reached metadata ATTACH refusal", Action: presentationdiag.Stopped,
			Cause: info.Cause,
		}
		if frame := h.unitFrame.activeFrame; frame != nil && frame.Incarnation == h.render.epoch {
			event.At.FrameKnown, event.At.Frame = true, frame.Ordinal
		}
		omit := h.presentationDiagnostics.Policy() == presentationdiag.Degrade
		if omit {
			event.Isolation = "omit only the unattached metadata visual after completed clone retirement; retain the real Parent and execute remaining metadata"
			event.Action = presentationdiag.Isolated
		}
		if err := h.presentationDiagnostics.Observe(event); err != nil {
			return false, err
		}
		if err := o.check(); err != nil {
			return false, err
		}
		if body.Serial != serial || body.Generation != generation || h.render.epoch != epoch {
			return false, errors.New("Plot ATTACH diagnostic observation changed its entered generation")
		}
		return omit, nil
	}
}
