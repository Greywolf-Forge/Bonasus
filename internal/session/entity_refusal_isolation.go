//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"fmt"
	"os"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/presentationdiag"
)

type entityRefusal struct {
	owner     presentationdiag.Owner
	operation string
}

func (h *services) isolateEntityRefusal(model presentation.EntitySpatialModel, operation string, cause error) error {
	journal := h.presentationDiagnostics
	if cause == nil || journal == nil || journal.Policy() != presentationdiag.Degrade || !unitFrameDrawRefusalOnly(cause) {
		return cause
	}
	owner, plot, source := entityRefusalIdentity(model)
	owner.Incarnation = h.render.epoch
	event := presentationdiag.Event{
		Family: "entity_model", Operation: operation, Source: source,
		Callsite: "session.dispatchUnitSpatial", Owner: owner, Plot: plot,
		Prefix:    "model stopped at its own reached prefix; shared TIME already completed",
		Isolation: "omit only the rest of this model; later models keep their source order",
		Action:    presentationdiag.Isolated, Cause: cause.Error(),
	}
	if frame := h.unitFrame.activeFrame; frame != nil && frame.Incarnation == h.render.epoch {
		event.At.FrameKnown, event.At.Frame = true, frame.Ordinal
	}

	key := entityRefusal{owner, operation}
	if _, seen := h.render.entityRefusals[key]; !seen {
		if h.render.entityRefusals == nil {
			h.render.entityRefusals = make(map[entityRefusal]struct{})
		}
		h.render.entityRefusals[key] = struct{}{}
		fmt.Fprintf(os.Stderr, "%s %d member %d at %d,%d (%s) is not drawn, %s: %s\n",
			owner.Kind, owner.Serial, owner.Member, plot.X, plot.Y, source, operation, event.Cause)
	}
	return journal.Observe(event)
}

func entityRefusalIdentity(model presentation.EntitySpatialModel) (owner presentationdiag.Owner, plot presentationdiag.Point, source string) {
	owner.Member = -1
	unit := func(b *entityBinding) {
		if b != nil && b.UnitBody != nil {
			owner.Generation = b.UnitBody.Generation
			plot = presentationdiag.Point{Known: true, X: b.UnitBody.X, Y: b.UnitBody.Y}
		}
	}
	switch m := model.(type) {
	case *unitSubRuntime:
		owner.Kind, owner.Member, source = "UnitSub", m.ordinal, m.art.nif
		if m.owner != nil {
			owner.Serial = m.owner.serial
			unit(m.owner.binding)
		}
	case *entityBinding:
		owner.Serial = m.Serial
		switch {
		case m.isPlotEntity():
			owner.Kind = "Plot"
			if m.PlotBody != nil {
				owner.Generation = m.PlotBody.Generation
				plot = presentationdiag.Point{Known: true, X: m.PlotBody.At.X, Y: m.PlotBody.At.Y}
			}
		case m.Kind == CityEntity:
			owner.Kind = "City"
		default:
			owner.Kind = "Unit"
			unit(m)
		}
	case *worldFlagRecord:
		owner.Kind, owner.Serial, source = "WorldFlag", m.state.Serial, m.state.Appearance.KFM
		plot = presentationdiag.Point{Known: true, X: m.state.PlotX, Y: m.state.PlotY}
	case *yieldSymbolOwner:
		owner.Kind, owner.Serial, source = "YieldSymbol", m.serial, m.path
	case *ordinaryEffectModel:
		owner.Kind = "Effect"
		if m.origin != nil {
			source = m.origin.SourceModelPath()
		}
	case *mapSignRecord:
		owner.Kind = "Sign"
	default:
		owner.Kind = fmt.Sprintf("%T", model)
	}
	return owner, plot, source
}
