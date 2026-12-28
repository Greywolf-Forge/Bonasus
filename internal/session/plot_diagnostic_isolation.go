//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"

	"bonasusx5/internal/presentationdiag"
	"bonasusx5/internal/terrain"
)

func (h *services) isolatePlotFallback(b *entityBinding, v *terrain.PlotLayout, a *terrain.PlotAsset, cause error) (bool, error) {
	if b == nil {
		return false, nil
	}
	info, eligible := b.plotCurrent.FallbackPreparationIsolation(a, cause)
	if !eligible || h.presentationDiagnostics == nil {
		return false, nil
	}
	if b.PlotBody == nil || v == nil || len(v.Fallback) == 0 ||
		a != &v.Fallback[len(v.Fallback)-1] || a.Current != nil || a.PlacedModel != nil {
		return false, errors.New("Plot diagnostic isolation lost its unattached fallback owner")
	}
	event := presentationdiag.Event{
		Family: "particle_modifier_update", Operation: info.Operation,
		Source: info.Path, AssetSHA256: info.Reference.SHA256,
		ObjectKnown: true, Object: uint32(info.Record), Controller: info.Receiver,
		Callsite: "session.appendPlotFallback",
		Owner: presentationdiag.Owner{Kind: "Plot", Incarnation: h.render.epoch,
			Serial: b.PlotBody.Serial, Generation: b.PlotBody.Generation, Member: -1},
		Plot:   presentationdiag.Point{Known: true, X: b.PlotBody.At.X, Y: b.PlotBody.At.Y},
		Prefix: info.Prefix, Isolation: "STRICT retains the reached refusal", Action: presentationdiag.Stopped,
		Cause: info.Cause,
	}
	if frame := h.unitFrame.activeFrame; frame != nil && frame.Incarnation == h.render.epoch {
		event.At.FrameKnown, event.At.Frame = true, frame.Ordinal
	}
	isolated := h.presentationDiagnostics.Policy() == presentationdiag.Degrade
	if isolated {

		v.Fallback[len(v.Fallback)-1] = terrain.PlotAsset{}
		v.Fallback = v.Fallback[:len(v.Fallback)-1]
		v.Omitted = append(v.Omitted, terrain.PlotOmittedRepresentation{
			Source: info.Path, AssetSHA256: info.Reference.SHA256,
			Receiver: info.Receiver, Operation: info.Operation, Record: info.Record,
		})
		event.Isolation = "omit unattached visual after completed detached clone retirement; publish only the remaining real graph"
		event.Action = presentationdiag.Isolated
	}
	if err := h.presentationDiagnostics.Observe(event); err != nil {
		return false, err
	}
	return isolated, nil
}
