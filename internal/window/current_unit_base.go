//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"image"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/silvestris"
)

type residentUnitBase struct {
	extent            image.Point
	raster            string
	extra             int
	clamp, filter, uv uint32
	flags             uint16
	threshold         uint8
	unlit             bool
}

func (c currentDrawContext) unitBaseLayout(shape *nap.RestShape, extra int, unlit bool) (residentUnitBase, bool) {
	if c.space.kind != currentDrawMap || c.legacyMap == nil || c.target.owner != nil ||
		c.sourceClip != nil || c.waterPlot || c.displayProfile != sourceDisplayMIXTypedADD ||
		shape.Alpha == nil || shape.Texturing == nil || len(shape.Texturing.Textures) == 0 ||
		sourceDisplayOrdinaryOneOneCandidate(shape) {
		return residentUnitBase{}, false
	}
	raster, err := spatialBodyRaster(shape, false)
	if err != nil {
		return residentUnitBase{}, false
	}
	base := &shape.Texturing.Textures[0]
	return residentUnitBase{
		extent: c.space.extent, raster: raster, extra: extra, unlit: unlit,
		clamp: base.Clamp, filter: base.Filter, uv: base.UVSet,
		flags: shape.Alpha.Flags, threshold: shape.Alpha.Threshold,
	}, true
}

func (c currentDrawContext) rememberUnitBase(inputs currentRigidDrawOperands, shape *nap.RestShape, part *spatialPart, extra int) {
	if _, ok := inputs.(*nap.CurrentRigidDrawObservation); !ok || !silvestris.GPU() ||
		part.rigidUniforms == nil || part.resident == nil || part.currentProgram != nil ||
		part.currentEnvironment != nil || part.currentDecals != nil || !part.displayTarget.domain {
		return
	}
	if key, ok := c.unitBaseLayout(shape, extra, part.currentLight == nil); ok {
		part.rigidUniforms.unitBase = &key
	}
}

func (c currentDrawContext) repeatUnitBase(key *residentUnitBase, row *nap.CurrentRigidDrawObservation, shape *nap.RestShape, part *spatialPart, class int32) (cachedTexture, bool, error) {
	var zero cachedTexture
	if !silvestris.GPU() || part.bodyClass != int(class) || part.renderLayer != plotUnitLayer ||
		part.currentSkin != nil || part.currentProgram != nil || part.currentEnvironment != nil ||
		part.currentDecals != nil || part.resident == nil || part.mesh == nil || part.node == nil ||
		part.material == nil || part.rigidUniforms.material != part.material || part.currentSampler.observed ||
		(part.currentLight == nil) != key.unlit || part.currentLight != nil && part.currentLight.specularProgram {
		return zero, false, nil
	}
	access, err := c.window.drawAccess()
	if err != nil || c.check() != nil {
		return zero, false, nil
	}
	light, extra, lightless, err := currentUnitLightBank(row)
	if err != nil {
		return zero, false, nil
	}
	layout, ok := c.unitBaseLayout(shape, len(extra), lightless.complete)
	if !ok || layout != *key {
		return zero, false, nil
	}
	base, err := currentUnitDefaultSource(shape, nil)
	if err != nil {
		return zero, false, nil
	}

	if present, err := currentDefaultDecalPresent(shape); err != nil || present {
		return zero, false, nil
	}
	if lightless.complete {
		if _, err := currentRigidLightlessMaterial(shape, lightless); err != nil {
			return zero, false, nil
		}
	}
	if projected, err := row.ProjectedEffects(); err != nil || len(projected) != 0 {
		return zero, false, nil
	}
	if env, err := row.Environment(); err != nil || env != nil {
		return zero, false, nil
	}
	target, err := access.contourBaseTarget(c.parent, c.displayProfile)
	if err != nil || target != part.displayTarget {
		return zero, false, nil
	}
	pool, err := access.sharedGeometry()
	if err != nil {
		return zero, false, nil
	}
	tex, err := currentOrdinaryEnvironmentTexture(pool, base)
	if err != nil || len(tex.levels) != 0 {
		return zero, false, nil
	}
	world, err := row.DrawTransform()
	if err != nil {
		return zero, false, nil
	}
	resident := part.resident.resource
	if resident == nil || shape.CurrentGeometryData() == nil || shape.CurrentGeometryData().Resident() != resident ||
		!resident.GeometryReady() || !resident.sameNativeData(part) {
		return zero, false, nil
	}

	c.invalidateUntrackedCurrentLight(false)
	if err := c.window.bindMainSampler(part, "albedo_tex", tex); err != nil {
		return tex, true, err
	}
	part.currentBaseTexture = tex.ref
	part.selectRigidUniforms(true)
	writes := rigidPublication{access: access, pool: pool, light: light, extra: extra, emission: lightless.complete}
	return tex, true, c.publishRigid(row, shape, part, world, &writes)
}
