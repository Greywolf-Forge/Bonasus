//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
)

type currentLight0ColorPolicy struct {
	valid         bool
	diffuseColor0 bool
}

func selectCurrentLight0ColorPolicy(sh *nap.RestShape, bind nap.CurrentLightBindObservation, ordinary OrdinaryLightingState) (currentLight0ColorPolicy, error) {
	selection, complete, err := bind.LightSelection()
	if err != nil {
		return currentLight0ColorPolicy{}, err
	}
	if !complete {
		return currentLight0ColorPolicy{}, &nap.UnsupportedCurrent{Operation: "CURRENT LIGHT0/COLOR0 requires a completed Bind observation"}
	}
	if _, known := bind.ObservedEffectState(); !known {
		return currentLight0ColorPolicy{}, &nap.UnsupportedCurrent{Operation: "CURRENT LIGHT0/COLOR0 has no reached effect-state observation"}
	}
	return selectCurrentLight0ColorValues(sh, selection, ordinary)
}

func selectCurrentLight0ColorValues(sh *nap.RestShape, selection nap.CurrentLightSelection, ordinary OrdinaryLightingState) (currentLight0ColorPolicy, error) {
	refuse := func(detail string) (currentLight0ColorPolicy, error) {
		return currentLight0ColorPolicy{}, &refusedMaterial{nap.UnsupportedCurrent{Operation: "CURRENT LIGHT0/COLOR0: " + detail}}
	}
	if err := validateLight0ColorShape(sh); err != nil {
		return currentLight0ColorPolicy{}, err
	}
	if !ordinary.Observed {
		return refuse("ordinary RS141 is unknown")
	}

	if !selection.Lighting || selection.UsesLights || len(selection.Lights) != 0 {
		return refuse("requires lighting enabled and the actual empty LIGHT0 bank")
	}
	if selection.GlobalAmbient != 0xff000000 {
		return refuse("requires the observed opaque-black RS139")
	}

	material := selection.EmissiveSource == 0 && selection.AmbientSource == 0 && selection.DiffuseSource == 0
	color0 := selection.EmissiveSource == 0 && selection.AmbientSource == 1 && selection.DiffuseSource == 1
	if !material && !color0 {
		return refuse("retained material-source selectors are outside (0,0,0)/(0,1,1)")
	}

	return currentLight0ColorPolicy{valid: true, diffuseColor0: ordinary.ColorVertex && color0}, nil
}

func validateLight0ColorShape(sh *nap.RestShape) error {
	refuse := func(detail string) error {
		return &refusedMaterial{nap.UnsupportedCurrent{Operation: "CURRENT LIGHT0/COLOR0: " + detail}}
	}
	if sh == nil || !currentDefaultMaterial(sh) || sh.Bones != 0 || sh.SkinIssue != "" || sh.Material == nil {
		return refuse("requires default static geometry and its actual Material")
	}
	mode := sh.Raster.Vertex
	if mode == nil || mode.Light != 0 || (mode.Vertex != 0 && mode.Vertex != 2) {
		return refuse("requires the reached LIGHT0/MCS0-or-2 source program")
	}
	if sh.Texturing == nil || sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) == 0 ||
		!sh.Texturing.Textures[0].Enabled || !currentSingleBaseReader(sh) {
		return refuse("requires the existing single BASE/MODULATE reader")
	}
	if !sh.Data.HasVertexColors || len(sh.Positions) == 0 || len(sh.Data.VertexColors) != len(sh.Positions) ||
		sh.Data.AdditionalGeometryData != -1 {
		return refuse("requires the actual complete COLOR0 declaration without an additional stream")
	}
	if sh.Specular != nil && sh.Specular.Flags&1 != 0 {
		return refuse("enabled secondary is outside the qualified primary result")
	}
	m := sh.Material
	for _, word := range []float32{m.Emissive.X, m.Emissive.Y, m.Emissive.Z, m.Alpha,
		m.Ambient.X, m.Ambient.Y, m.Ambient.Z, m.Diffuse.X, m.Diffuse.Y, m.Diffuse.Z} {
		if math.IsNaN(float64(word)) || math.IsInf(float64(word), 0) {
			return errors.New("CURRENT LIGHT0/COLOR0 Material has a nonfinite reached word")
		}
	}
	for _, value := range sh.Data.VertexColors {
		for _, word := range []float32{value.X, value.Y, value.Z, value.W} {
			if math.IsNaN(float64(word)) || math.IsInf(float64(word), 0) {
				return errors.New("CURRENT LIGHT0/COLOR0 has a nonfinite declared color")
			}
		}
	}
	return nil
}

func invariantLight0Color(sh *nap.RestShape, observed currentRigidLightlessObservation) (currentLight0ColorPolicy, error) {
	if !observed.complete {
		return currentLight0ColorPolicy{}, &nap.UnsupportedCurrent{Operation: "LIGHT0/COLOR0 needs the actual empty light list"}
	}
	if err := validateLight0ColorShape(sh); err != nil {
		return currentLight0ColorPolicy{}, err
	}
	alpha := max(float32(0), min(float32(1), sh.Material.Alpha))
	for _, v := range sh.Data.VertexColors {
		if float32(packedCityColor(v)[3])/255 != alpha {
			return currentLight0ColorPolicy{}, &nap.UnsupportedCurrent{Operation: "LIGHT0/COLOR0 alpha depends on the retained material selector"}
		}
	}
	return currentLight0ColorPolicy{valid: true}, nil
}
