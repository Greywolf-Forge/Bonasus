//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"image"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type currentDrawContext struct {
	lightlessColor     currentLight0ColorPolicy
	window             *Window
	parent, unitParent nodeRef
	target             spatialTargetBorrow
	displayProfile     sourceDisplayTargetProfile
	space              currentDrawSpace
	sourceClip         *currentSourcePrimitiveClip
	waterPlot          bool
	mapCaption         bool
	mapObject          bool
	deferAlpha         bool
	legacyMap          *Land
	plotFog            *currentMapFogState
	privateCamera      *nap.CurrentShaderDrawCamera
	privateModel       *presentation.PrivateSceneModelInputs
	particleLightTree  *nap.CurrentTree
	sourceFrame        *SourceFrameV2
	lightDraw          *currentLightDrawBorrow
	packetSun          *currentPacketSun
	sourceMaterial     nap.CurrentSourceDrawMaterial
	attempt            *UnitDrawAttempt
	rigidPartial       **UnitFigurePartialSource
	prepareMaps        func() error
}

func (l *Land) currentDrawContext(plot float32, shift vec3) currentDrawContext {
	c := currentDrawContext{window: l.window, legacyMap: l,
		space: currentMapDrawSpace(image.Pt(l.report.Width, l.report.Height), plot, shift)}
	if w := l.window; w != nil {
		if r := w.sourceRendererFrameBinding; r != nil && r.early != nil && r.early.land == l {
			c.sourceFrame = r.early
		}
	}
	if l.units != nil {
		c.parent, c.unitParent = l.units.port, l.units.figureRoot
		c.displayProfile = l.units.sourceDisplayProfile
	}
	return c
}

func (w *Window) currentObjectDrawContext(target spatialTargetBorrow) (currentDrawContext, error) {
	port, err := target.resolve(w)
	if err != nil {
		return currentDrawContext{}, err
	}
	return currentDrawContext{window: w, parent: port, unitParent: port, target: target,
		displayProfile: target.profile, space: currentSourceDrawSpace()}, nil
}

func (c currentDrawContext) publishTransform(part *spatialPart, world [12]float64) error {
	matrix, err := c.space.matrix(world)
	if err != nil {
		return err
	}
	var root nodeRef
	if c.sourceClip != nil && part != nil && c.target.owner == c.window && part.displayTarget == c.target {

		root = c.parent
	} else if c.legacyMap != nil && c.legacyMap.window == c.window && c.legacyMap.units != nil &&
		c.parent == c.legacyMap.units.port && c.unitParent == c.legacyMap.units.figureRoot {
		root = c.parent
		if part != nil && part.renderLayer == plotUnitLayer {
			root = c.unitParent
		}
	}
	return c.window.publishCurrentNativeTransform(part, matrix, root)
}

func (c currentDrawContext) contourBaseTarget() (spatialTargetBorrow, error) {
	return c.window.currentContourBaseTargetFor(c.parent, c.displayProfile)
}

func (c currentDrawContext) environmentTarget() (spatialTargetBorrow, error) {
	return c.window.currentSourceDisplayEnvironmentTargetFor(c.parent, c.displayProfile)
}

func (c currentDrawContext) prepareEnvironment(pool *GeometryResidency, shape *nap.RestShape,
	part *spatialPart, effect *nap.CurrentEffectObservation) (*currentEnvironmentPass, cachedTexture, error) {
	return c.window.prepareCurrentOrdinaryEnvironmentSrcAlphaADD(pool, shape, part, effect, c.environmentTarget)
}

func (c currentDrawContext) publishDecals(shape *nap.RestShape, part *spatialPart, chain *currentDecalChain, environment bool) error {
	var legacy func(*spatialPart) error
	if c.legacyMap != nil {
		legacy = func(p *spatialPart) error { return c.legacyMap.bindUnitMapFog(p, [3]float32{}) }
	}
	return c.window.publishCurrentOrdinaryDecals(shape, part, chain, environment, legacy)
}

func (c currentDrawContext) rigidLayer(unit, flag bool) int {
	if unit || flag {
		return plotUnitLayer
	}
	if c.mapCaption {
		return mapCaptionLayer
	}
	return ordinarySceneLayer
}

func (c currentDrawContext) checkOperands() error {
	if c.window == nil || c.parent == nil {
		return errors.New("CURRENT draw lacks its actual Window target")
	}
	if c.sourceClip != nil {
		if c.space.kind != currentDrawSourceWorld || c.target.owner == nil {
			return errors.New("primitive clip requires its actual source-world target")
		}
		if err := c.sourceClip.validate(); err != nil {
			return err
		}
	}
	return nil
}

func (c currentDrawContext) check() error {
	if err := c.checkOperands(); err != nil {
		return err
	}
	if c.target.owner != nil {
		port, err := c.target.resolve(c.window)
		if err != nil {
			return err
		}
		if port != c.parent {
			return errors.New("CURRENT draw target differs from its retained parent")
		}
	}
	return nil
}

func (w *Window) currentOrdinaryBaseSamplerInput(filter, clamp uint32) (nap.CurrentOrdinaryBaseSamplerInput, error) {
	value, err := w.CaptureCurrentOrdinarySampler(filter, clamp)
	if err != nil {
		return nap.CurrentOrdinaryBaseSamplerInput{}, err
	}
	snapshot, err := value.Snapshot()
	return nap.CurrentOrdinaryBaseSamplerInput(snapshot), err
}

func (c currentDrawContext) prepareSourceBase(shape *nap.RestShape) (CurrentOrdinarySampler, error) {
	refreshed, words, err := c.sourceMaterial.PrepareBaseSampler(c.window.currentOrdinaryBaseSamplerInput)
	if err != nil {
		return CurrentOrdinarySampler{}, err
	}
	if refreshed.Texturing == nil || len(refreshed.Texturing.Textures) == 0 {
		return CurrentOrdinarySampler{}, errors.New("SOURCE preparation lost its reached Map0")
	}
	captured, err := currentObservedBaseSampler(words, refreshed.Texturing.Textures[0])
	if err != nil {
		return CurrentOrdinarySampler{}, err
	}
	shape.Texturing = refreshed.Texturing
	return captured, nil
}
