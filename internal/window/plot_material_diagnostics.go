//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"os"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentationdiag"
)

type presentationLimitationReceiver struct {
	observe func(presentationdiag.Event)
	active  bool
}

func (w *Window) BindPresentationLimitations(observe func(presentationdiag.Event)) (func(), error) {
	if w == nil || observe == nil || w.presentationLimitations != nil {
		return nil, errors.New("presentation limitations require one active WORLD observer")
	}
	owner := &presentationLimitationReceiver{observe: observe, active: true}
	w.presentationLimitations = owner
	return func() {
		owner.active = false
		owner.observe = nil
		if w.presentationLimitations == owner {
			w.presentationLimitations = nil
		}
	}, nil
}

type plotMaterialDiagnostics struct {
	receiver *presentationLimitationReceiver
	owner    presentationdiag.Owner
	at       presentationdiag.Moment
}

func (l *Land) plotMaterialDiagnostics(n *plotNodes, owner placedModelOwner) plotMaterialDiagnostics {
	d := plotMaterialDiagnostics{
		receiver: l.window.presentationLimitations,
		owner:    presentationdiag.Owner{Kind: "Plot", Serial: owner.serial, Generation: n.generation, Member: -1},
		at:       presentationdiag.Moment{FrameKnown: l.plotFrameOrdinal != 0, Frame: l.plotFrameOrdinal},
	}
	if l.plotPublications != nil {
		d.owner.Incarnation = l.plotPublications.incarnation
	}
	return d
}

type materialLimitation struct {
	family, operation, reason string
}

func (e *materialLimitation) Error() string { return e.reason }

type refusedMaterial struct{ nap.UnsupportedCurrent }

func (e *refusedMaterial) Unwrap() error { return &e.UnsupportedCurrent }

func (l *Land) isolatePlotRefusal(n *plotNodes, serial uint64, err error) error {
	var refused *refusedMaterial
	if !errors.As(err, &refused) {
		return err
	}

	if n.current.refusal == err.Error() {
		return nil
	}
	n.current.refusal = err.Error()
	d := l.plotMaterialDiagnostics(n, placedModelOwner{serial: serial})
	if owner := d.receiver; owner != nil && owner.active {
		owner.observe(presentationdiag.Event{
			Family: "source_material_program", Operation: "DRAW", Controller: "CURRENT Plot material",
			Callsite: "Land.publishCurrentPlotEffects", Owner: d.owner, At: d.at,
			Prefix: "shared Plot stopped at its reached draw prefix; later Plots continue",
			Action: presentationdiag.ObservedLimitation, Disposition: presentationdiag.ShapeOmitted,
			Cause: n.current.refusal,
		})
	}
	fmt.Fprintln(os.Stderr, "Incomplete Plot draw:", n.current.refusal)
	return nil
}

func missingMaterialBase(reason string) error {
	return &materialLimitation{"source_material_base", "BASE", reason}
}

func missingMaterialStage(stage int) error {
	return &materialLimitation{"source_material_stage", fmt.Sprintf("STAGE_%d", stage), fmt.Sprintf("unbound material stage %d", stage)}
}

func (m *plotModelFigure) observeMaterialRefusal(sh *nap.RestShape, cause error) {
	var limitation *materialLimitation
	if errors.As(cause, &limitation) {
		m.observeMaterialLimitation(sh, *limitation, presentationdiag.ShapeOmitted,
			"Land.materializePlotPart", "existing material admission refused; caller omitted this shape and continued")
	}
}

func (m *plotModelFigure) observeMaterialBase(sh *nap.RestShape) {
	m.observeMaterialLimitation(sh,
		materialLimitation{"source_material_environment", "ENV", "retained gloss stage requires the environment pass"},
		presentationdiag.BaseShaderReturned, "plotModelFigure.material",
		"BASE shader returned successfully; GLOSS has no environment pass; later texture binding and native draw are separate")
}

func (m *plotModelFigure) observeMaterialLimitation(sh *nap.RestShape, limitation materialLimitation, disposition presentationdiag.LimitationDisposition, callsite, prefix string) {
	e := presentationdiag.Event{
		Family: limitation.family, Operation: limitation.operation,
		Source: m.details.Path, AssetSHA256: m.details.Source.SHA256,
		ObjectKnown: m.ref.Current == nil && m.ref.Metadata == nil && m.ref.Replacement == nil,
		Controller:  "legacy Plot material", Callsite: callsite,
		Owner: m.diagnostics.owner, At: m.diagnostics.at,
		Prefix: prefix, Action: presentationdiag.ObservedLimitation,
		Disposition: disposition, Cause: sh.Name + ": " + limitation.reason,
	}
	if e.ObjectKnown {
		e.Object = sh.Object
	} else {
		namespace := "Metadata"
		if m.ref.Current != nil {
			namespace = "CURRENT"
		} else if m.ref.Replacement != nil {
			namespace = "Replacement"
		}
		e.Prefix += "; shape namespace=" + namespace + "; original SOURCE record unknown; AssetRef is model context"
	}

	m.details.Limitations = append(m.details.Limitations, e)
	if owner := m.diagnostics.receiver; owner != nil && owner.active {
		owner.observe(e)
	}
}
