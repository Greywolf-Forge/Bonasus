//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
)

func (c currentDrawContext) particleBaseTarget(actual RendererIdentity, shape *nap.RestShape) (spatialTargetBorrow, error) {
	if actual.Backend != RendererForwardPlus || c.displayProfile != sourceDisplayMIXTypedADD {
		return c.target, currentOrdinaryEnvironmentBackend(actual)
	}
	if err := admitForwardParticleBase(shape); err != nil {
		return spatialTargetBorrow{}, err
	}
	target, err := c.contourBaseTarget()
	if err != nil {
		return spatialTargetBorrow{}, err
	}
	if err = c.checkParticleTarget(target); err != nil {
		return spatialTargetBorrow{}, err
	}
	return target, nil
}

func admitForwardParticleBase(shape *nap.RestShape) error {
	if shape == nil || shape.Alpha == nil || shape.Alpha.Flags&1 == 0 || hasSpatialGlow(shape) {
		return &nap.UnsupportedCurrent{Operation: "Forward particle requires a single BASE and enabled source alpha blend"}
	}
	mode, _, err := spatialBlend(shape.Alpha)
	if err != nil {
		return err
	}
	if mode != "blend_mix" && !spatialWeightedOutput(shape) && !litParticleOneOne(shape) {
		return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("Forward particle unsupported blend alpha=%+v vertex=%+v textures=%q", shape.Alpha, shape.Raster.Vertex, shape.TextureFiles)}
	}
	return nil
}

func (c currentDrawContext) checkParticleTarget(target spatialTargetBorrow) error {
	if c.target.owner != nil {
		if target != c.target {
			return errors.New("retained particle changed its actual target borrow")
		}
		return nil
	}
	if c.space.kind != currentDrawMap || target.owner == nil || target.owner != c.window || !target.domain || target.profile != sourceDisplayMIXTypedADD || c.displayProfile != target.profile {
		return errors.New("particle has no matching source-domain port")
	}
	port, err := target.resolve(c.window)
	if err != nil {
		return err
	}
	if port != c.parent {
		return errors.New("retained particle changed its actual map port")
	}
	return nil
}

func spatialWeightedOutput(sh *nap.RestShape) bool {
	return sh != nil && spatialWeighted(sh.Alpha)
}

func (part *spatialPart) weightedOutput(sh *nap.RestShape, slot int) bool {
	if part.fixed != nil {
		return part.fixed.weighted()
	}
	if !spatialWeightedOutput(sh) || part.currentGenerated != nil || part.currentParticle != nil || slot > 0 {
		return false
	}
	if part.currentSkin != nil {
		return slot == 0 && !hasSpatialGlow(sh) && skinBaseWeighted(sh)
	}

	return slot < 0 || !hasSpatialGlow(sh) || part.mapping != nil && part.mapping.retained &&
		(part.currentLight != nil || currentOrdinaryLightlessProgram(sh))
}

func checkSpatialWeightedCode(code string, alpha *nap.NIFAlphaPropertyRaw) error {
	mode, tail, err := spatialBlend(alpha)
	if err != nil {
		return err
	}
	if strings.Count(code, spatialDisplayRGB) != 1 || strings.Count(code, "display_rgb(") != 2 ||
		strings.Count(code, tail) != 1 || strings.Count(code, ","+mode) != 1 || strings.Contains(code, "albedo_tex:source_color") ||
		strings.Contains(code, "glow_tex:source_color") {
		return errors.New("weighted blend lost its raw BASE, source factors or single display transfer")
	}
	return nil
}

func litParticleOneOne(sh *nap.RestShape) bool {
	if !sourceDisplayOrdinaryOneOneCandidate(sh) || sh.Raster.Vertex == nil ||
		sh.Raster.Vertex.Light != 1 || (sh.Raster.Vertex.Vertex != 0 && sh.Raster.Vertex.Vertex != 2) ||
		hasSpatialGlow(sh) {
		return false
	}
	alpha, err := sourceDisplayOrdinaryOneOneAlpha(sh.Alpha)
	return err == nil && (alpha.Flags&(1<<9) == 0 || alpha.Flags>>10&7 == 4 && alpha.Threshold == 0)
}
