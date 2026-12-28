//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentationdiag"
)

func (h *services) bindUnitAttachmentIsolation(host *nap.CurrentAttachServices, sub *unitSubRuntime, q unitSubQueries) {
	if h == nil || h.presentationDiagnostics == nil || host == nil || sub == nil || sub.owner == nil || q.body == nil {
		return
	}
	q.sub = sub
	body, runtime, assets, journal := q.body, sub.owner, h.graphicsAssets, h.presentationDiagnostics
	serial, generation, epoch, art := body.Serial, body.Generation, h.render.epoch, sub.art.identity
	root, ref, origin, output := sub.root, sub.rootOwner.Borrow(), sub.origin, sub.modelOutput
	check := func(refusal nap.CurrentAttachPreparationRefusal) error {
		if err := q.check(); err != nil {
			return err
		}
		if q.host != h || h.presentationDiagnostics != journal || h.graphicsAssets != assets ||
			body.Serial != serial || body.Generation != generation || h.render.epoch != epoch ||
			body.runtime != runtime || sub.owner != runtime || q.ordinal != sub.ordinal ||
			q.art != art || sub.art.identity != art || sub.failed != nil {
			return errors.New("Unit ATTACH diagnostic observation lost its entered physical Sub lifetime")
		}
		if ref.IsNull() || sub.root != root || sub.rootOwner.Borrow() != ref ||
			sub.modelArgument.Borrow() != ref || sub.origin != origin || origin == nil ||
			sub.modelOutput != output || output == nil || output.Origin != origin {
			return errors.New("Unit ATTACH diagnostic observation lost its entered model caller owners")
		}
		acquired, err := output.RootReference()
		if err != nil {
			return err
		}
		if acquired != ref {
			return errors.New("Unit ATTACH diagnostic observation changed its acquired model output")
		}
		tree, physical, err := ref.Resolve()
		if err != nil {
			return err
		}
		if tree != runtime.tree || tree != refusal.Tree || physical != root || physical != refusal.Body {
			return errors.New("Unit ATTACH diagnostic refusal belongs to another physical model body")
		}
		return nil
	}
	host.IsolatePreparationRefusal = func(refusal nap.CurrentAttachPreparationRefusal) (bool, error) {
		if err := check(refusal); err != nil {
			return false, err
		}
		info := refusal.Preparation
		event := presentationdiag.Event{
			Family: "particle_modifier_update", Operation: info.Operation,
			Source: info.Path, AssetSHA256: info.Reference.SHA256,
			ObjectKnown: true, Object: uint32(info.Record), Controller: info.Receiver,
			Callsite: "session.bindUnitAttachmentIsolation",
			Owner: presentationdiag.Owner{Kind: "Unit", Incarnation: epoch,
				Serial: serial, Generation: generation, Member: sub.ordinal},
			Plot:      presentationdiag.Point{Known: true, X: body.X, Y: body.Y},
			Prefix:    fmt.Sprintf("%s; Unit metadata ATTACH body=%d target=%d info=%d token=%q; main output, argument and Sub+0C retained; no child output or attachment", info.Prefix, refusal.Body, refusal.Target, refusal.Info.ID, refusal.Token),
			Isolation: "STRICT retains the reached metadata ATTACH refusal", Action: presentationdiag.Stopped,
			Cause: info.Cause,
		}
		if frame := h.unitFrame.activeFrame; frame != nil && frame.Incarnation == epoch {
			event.At.FrameKnown, event.At.Frame = true, frame.Ordinal
		}
		omit := journal.Policy() == presentationdiag.Degrade
		if omit {
			event.Isolation = "omit only the unattached metadata visual after completed clone retirement; retain the real Unit model and execute remaining metadata and caller suffix"
			event.Action = presentationdiag.Isolated
		}
		if err := journal.Observe(event); err != nil {
			return false, err
		}
		if err := check(refusal); err != nil {
			return false, err
		}
		return omit, nil
	}
}
