//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"math"

	"bonasusx5/internal/nap"
)

type currentPacketSun struct {
	active nap.CurrentBoundLight
}

func (s *currentPacketSun) take() nap.CurrentBoundLight {
	if s == nil {
		return nap.CurrentBoundLight{}
	}
	last := s.active
	s.active = nap.CurrentBoundLight{}
	return last
}

type currentOrdinaryEmission struct {
	empty    currentRigidLightlessObservation
	primary  *vec3
	retained nap.CurrentBoundLight
}

func (p currentOrdinaryEmission) valid() bool {
	return p.empty.complete || p.primary != nil
}

func observePacketEmission(inputs currentRigidDrawOperands, sh *nap.RestShape, sun nap.CurrentEffectProvenance, previous nap.CurrentBoundLight) (currentOrdinaryEmission, error) {
	if !currentOrdinaryLightlessProgram(sh) {
		return currentOrdinaryEmission{}, nil
	}
	if _, err := inputs.EffectState(); err != nil {
		return currentOrdinaryEmission{}, err
	}
	lights, err := inputs.LightBindings()
	if err != nil {
		return currentOrdinaryEmission{}, err
	}
	if len(lights) == 0 {
		return currentOrdinaryEmission{empty: currentRigidLightlessObservation{complete: true}}, nil
	}
	if err := checkCurrentOrdinarySunScope(inputs, sun); err != nil {
		return currentOrdinaryEmission{}, err
	}
	light, err := currentOrdinarySingleSun(lights, sun)
	if err != nil {
		return currentOrdinaryEmission{}, err
	}
	if err := light.Admit(); err != nil {
		return currentOrdinaryEmission{}, err
	}
	return directionalPacketEmission(sh, light, previous)
}

func directionalPacketEmission(sh *nap.RestShape, light, previous nap.CurrentBoundLight) (currentOrdinaryEmission, error) {
	v, err := currentRigidEmissionMaterial(nil, sh)
	if err != nil {
		return currentOrdinaryEmission{}, err
	}
	rig, err := (&currentRigidLight{}).fixedFunctionBoundLight(light)
	if err != nil {
		return currentOrdinaryEmission{}, err
	}
	value := vec3{v.X, v.Y, v.Z}
	p := currentOrdinaryEmission{primary: &value}
	if previous.Kind == nap.DynamicDirectionalLight && previous.Identity == light.Identity && previous.State == light.State && rig.Enabled {
		p.retained = light
	}
	if invariantOrdinaryEmission(sh, rig) {
		return p, nil
	}
	if p.retained.Kind != nap.DynamicDirectionalLight || sh.Data.HasNormals || len(sh.Data.Normals) != 0 {
		return currentOrdinaryEmission{}, &nap.UnsupportedCurrent{Operation: "LIGHT0 needs a known retained directional light and an absent NORMAL or invariant emission"}
	}

	a := sh.Material.Ambient
	value.X += a.X * rig.Ambient[0]
	value.Y += a.Y * rig.Ambient[1]
	value.Z += a.Z * rig.Ambient[2]
	for _, w := range []float32{value.X, value.Y, value.Z} {
		if math.IsNaN(float64(w)) || math.IsInf(float64(w), 0) {
			return currentOrdinaryEmission{}, &nap.UnsupportedCurrent{Operation: "nonfinite retained directional primary"}
		}
	}
	return p, nil
}

func currentTreeEmissionBase(inputs currentRigidDrawOperands, sh *nap.RestShape, part *spatialPart, fw, fh int, sun nap.CurrentEffectProvenance) (string, int, error) {
	lights, err := inputs.LightBindings()
	if err != nil {
		return "", -1, err
	}
	if len(lights) != 0 {
		if err := checkCurrentOrdinarySunScope(inputs, sun); err != nil {
			return "", -1, err
		}
		light, err := currentOrdinarySingleSun(lights, sun)
		if err != nil {
			return "", -1, err
		}
		return currentBoundEmissionBase(inputs, sh, part, fw, fh, &light)
	}
	return currentBoundEmissionBase(inputs, sh, part, fw, fh, nil)
}

func currentUnitEmissionBase(inputs currentRigidDrawOperands, sh *nap.RestShape, part *spatialPart, fw, fh int, light nap.CurrentBoundLight, extra []nap.CurrentBoundLight, empty currentRigidLightlessObservation) (string, int, error) {
	if len(extra) != 0 {
		return "", -1, errCurrentRigidNormalColor
	}
	if empty.complete && light == (nap.CurrentBoundLight{}) {
		return currentBoundEmissionBase(inputs, sh, part, fw, fh, nil)
	}
	if empty.complete || light.Kind != nap.DynamicDirectionalLight {
		return "", -1, errCurrentRigidNormalColor
	}
	return currentBoundEmissionBase(inputs, sh, part, fw, fh, &light)
}

func currentBoundEmissionBase(inputs currentRigidDrawOperands, sh *nap.RestShape, part *spatialPart, fw, fh int, light *nap.CurrentBoundLight) (string, int, error) {
	if !currentOrdinaryLightlessProgram(sh) || !currentSingleBaseReader(sh) || ordinaryBaseSlot(sh) != 0 {
		return "", -1, errCurrentRigidNormalColor
	}
	if _, err := sh.CurrentGeometryData().StaticSourceAllocation(); err != nil {
		return "", -1, err
	}
	if _, err := currentRigidEmissionMaterial(nil, sh); err != nil {
		return "", -1, err
	}
	if _, err := inputs.EffectState(); err != nil {
		return "", -1, err
	}
	if light != nil {
		if err := light.Admit(); err != nil {
			return "", -1, err
		}
		rig, err := (&currentRigidLight{}).fixedFunctionBoundLight(*light)
		if err != nil {
			return "", -1, err
		}
		if !invariantOrdinaryEmission(sh, rig) {
			return "", -1, errCurrentRigidNormalColor
		}
	}
	reader := currentRigidSurfaceReader{slot: 0, retainedUV: true}
	code, slot, err := emitCurrentOrdinaryEmission(sh, part, fw, fh, &reader)
	if err == nil {
		part.mapping = retainedOrdinaryBaseUV(sh, slot)
	}
	return code, slot, err
}

func invariantOrdinaryEmission(sh *nap.RestShape, sun nap.FixedFunctionSun) bool {
	m := sh.Material
	noNormal := !sh.Data.HasNormals && len(sh.Data.Normals) == 0
	return m.Ambient == (nap.NIFVec3{}) && (noNormal || m.Diffuse == (nap.NIFVec3{})) || saturatedOrdinaryEmission(m, sun)
}

func saturatedOrdinaryEmission(m *nap.NIFMaterialPropertyRaw, sun nap.FixedFunctionSun) bool {
	nonnegative := func(v nap.NIFVec3, light [3]float32) bool {
		return v.X >= 0 && v.Y >= 0 && v.Z >= 0 && light[0] >= 0 && light[1] >= 0 && light[2] >= 0
	}
	e := m.Emissive
	return e.X >= 1 && e.Y >= 1 && e.Z >= 1 &&
		nonnegative(m.Ambient, sun.Ambient) && nonnegative(m.Diffuse, sun.Diffuse)
}
