//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
)

const currentUnitMaterialChangedReason = "Unit current sampler/raster changed beyond its retained program selection"

type currentDrawAdmissionRefusal struct {
	Source          string
	Object          uint32
	FogStateChanged bool
}

func (r *currentDrawAdmissionRefusal) Error() string { return currentUnitMaterialChangedReason }

type currentDrawRefusalKey struct {
	source string
	object uint32
}

type UnitDrawRefusal struct {
	Draw            UnitDrawSource
	Source          string
	Object          uint32
	Reason          string
	FogStateChanged bool
	NewDiagnostic   bool
}

func directCurrentDrawRefusal(err error) *currentDrawAdmissionRefusal {
	refusal, _ := err.(*currentDrawAdmissionRefusal)
	return refusal
}

func (p *currentUnitDrawPass) isolateAdmission(policy FailurePolicy) bool {
	if p.admission == nil || p.figure == nil || p.figure.current == nil {
		return false
	}
	isolated := policy == Degrade
	p.quarantined, p.report.Degraded = isolated, isolated
	refusal := p.admission
	current := p.figure.current
	if p.attempt != nil {
		if current.refusals == nil {
			current.refusals = make(map[currentDrawRefusalKey]struct{})
		}
		key := currentDrawRefusalKey{refusal.Source, refusal.Object}
		_, seen := current.refusals[key]
		current.refusals[key] = struct{}{}
		a := p.attempt
		if isolated {
			a.Degraded++
		}
		observation := UnitDrawRefusal{
			Draw: a.FailureSource, Source: refusal.Source, Object: refusal.Object,
			Reason: refusal.Error(), FogStateChanged: refusal.FogStateChanged,
			NewDiagnostic: !seen,
		}
		a.Refusals = append(a.Refusals, observation)
		if a.FirstRefusal == nil {
			first := observation
			a.FirstRefusal = &first
		}
	}
	return isolated
}

func currentDegradedSegmentAdmission(attempt *UnitDrawAttempt, segment presentation.UnitCurrentDrawSegment) error {
	if attempt == nil || attempt.Degraded == 0 || (segment.Flag == nil && segment.Effect == nil && segment.Parent == nil) {
		return nil
	}
	attempt.Stopped = true
	return errors.New("DEGRADE reached an unqualified mixed receiver after RAW admission refusal")
}

func validateIsolatedUnitMember(member presentation.UnitCurrentMember) error {
	for _, view := range member.Views {
		if view.Packet != nil || view.Generated != nil || view.Tree == nil || view.View.Space != -1 || view.View.Root < 0 {
			return errors.New("isolated CURRENT Unit suffix lacks a qualified RAW world-space view")
		}
		origin, exists := view.Tree.ImportAt(view.View.Import)
		if !exists || origin == nil || origin.Rig() == nil {
			return errors.New("isolated CURRENT Unit suffix changed its import namespace")
		}
		checked, err := origin.View(view.View.Root, view.View.Space)
		if err != nil {
			return err
		}
		if checked.Import != view.View.Import {
			return errors.New("isolated CURRENT Unit suffix changed its owning import")
		}
		if err := view.Tree.VisitCurrentDrawObjects(checked.Root, func(item nap.CurrentDrawObject) error {
			if item.View.Import != checked.Import {
				return nil
			}
			if item.Particle {
				return errors.New("isolated CURRENT Unit suffix reached an unqualified Particle")
			}
			return currentRawIsolationBorrows(view.Tree, item.Object)
		}); err != nil {
			return err
		}
	}
	return nil
}

func currentRawIsolationBorrows(tree *nap.CurrentTree, object int) error {
	skin, err := tree.GeometrySkin(object)
	if err != nil {
		return err
	}
	if skin == nil {
		return errors.New("CURRENT admission isolation requires physical RAW Skin")
	}
	selection, selected, err := tree.GeometryShaderSelection(object)
	if err != nil {
		return err
	}
	if !selected {
		return errors.New("CURRENT admission isolation lost its physical RAW selection")
	}
	profile, err := currentUnitRawSkinSelection(selection)
	if err != nil {
		return err
	}
	if profile.mech || selection.Technique.Source().EffectSHA256 != "eda14706e6db549e74efa7385dc7f1712e8217294cd80e41babd2cc9d8140cfd" {
		return errors.New("CURRENT admission isolation requires its qualified legacy RAW effect")
	}
	data, err := tree.GeometryData(object)
	if err != nil {
		return err
	}
	if data == nil {
		return errors.New("CURRENT admission isolation lost physical Geometry Data")
	}
	if _, err := data.DrawBorrow(); err != nil {
		return err
	}
	skinBorrow, err := tree.SkinRendererBorrow(skin)
	if err != nil {
		return err
	}
	if err = skinBorrow.Admit(); err != nil {
		return err
	}
	partition, err := tree.SkinPartitionRendererBorrow(skin)
	if err != nil {
		return err
	}
	return partition.Admit()
}

func (w *Window) FailurePolicy() FailurePolicy { return w.failurePolicy }
