//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (l *Land) currentForwardOrdinarySkinBaseTarget(sh *nap.RestShape, skin *currentOrdinarySkinSlot, slot int) (spatialTargetBorrow, error) {
	var c currentDrawContext
	if l != nil {
		c.window, c.legacyMap = l.window, l
	}
	return c.forwardSkinBaseTarget(sh, skin, slot)
}

func (c currentDrawContext) forwardSkinBaseTarget(sh *nap.RestShape, skin *currentOrdinarySkinSlot, slot int) (spatialTargetBorrow, error) {
	var zero spatialTargetBorrow
	if c.window == nil || sh == nil || skin == nil || skin.owner == nil ||
		skin.owner.pool == nil || skin.owner.pool.w != c.window ||
		!currentDefaultMaterial(sh) || sh.Bones == 0 || sh.SkinIssue != "" || sh.Coordinates != nap.ShapeModelLocal ||
		sh.Raster.Vertex == nil || (sh.Raster.Vertex.Vertex != 0 && !currentSkinVertexDiffuse(sh, skin)) || sh.Raster.Vertex.Light != 1 {
		return zero, &nap.UnsupportedCurrent{Operation: "Forward ordinary CPU Skin BASE requires its physical NULL-BC LIGHT1 P/N/UV0 and selected COLOR0 stream"}
	}
	direct := c.space.kind == currentDrawSourceWorld && c.legacyMap == nil
	selected, err := currentOrdinarySkinBaseMaterialSource(sh, direct && c.sourceMaterial != (nap.CurrentSourceDrawMaterial{}))
	if err != nil {
		return zero, err
	}
	mode, _, err := spatialBlend(sh.Alpha)
	if err != nil {
		return zero, err
	}
	oneOne := sourceDisplayOrdinaryOneOneCandidate(sh)
	if oneOne {
		if _, _, err := ordinaryOneOneBinding(sh, &spatialPart{currentSkin: skin}); err != nil {
			return zero, err
		}
	}
	if slot != 0 || selected != slot || (!direct && sh.Texturing.Textures[slot].HasTransform) ||
		sh.Texturing.Textures[slot].UVSet != 0 || mode != "blend_mix" && !skinBaseWeighted(sh) && !oneOne {
		return zero, &nap.UnsupportedCurrent{Operation: "Forward ordinary CPU Skin BASE requires Map0/UV0 and opaque/MIX, ONE/ONE or weighted output"}
	}
	if direct && ((!c.waterPlot && c.sourceMaterial == (nap.CurrentSourceDrawMaterial{})) || c.target.owner != c.window ||
		!c.target.domain || c.target.profile != sourceDisplayMIXTypedADD || c.waterPlot && c.sourceClip == nil) {
		return zero, &nap.UnsupportedCurrent{Operation: "Forward SOURCE Skin BASE requires its current material and typed target"}
	}
	data := sh.CurrentGeometryData()
	if data == nil {
		return zero, errors.New("Forward ordinary CPU Skin BASE lost its physical Data")
	}
	borrow, err := data.DrawBorrow()
	if err != nil {
		return zero, err
	}
	if !skin.owner.borrow.SameOwner(borrow) || skin.layout.VertexCount != len(sh.Positions) ||
		len(skin.positions) != len(sh.Positions) || len(skin.normals) != len(sh.Positions) {
		return zero, errors.New("Forward ordinary CPU Skin BASE changed its completed Data/stream owner")
	}
	if _, err = skin.nativeData(); err != nil {
		return zero, err
	}

	if !direct {
		return c.legacyMap.currentContourBaseTarget()
	}
	target, err := c.contourBaseTarget()
	if err != nil {
		return zero, err
	}
	if target != c.target {
		return zero, errors.New("Forward SOURCE Skin BASE changed its draw target")
	}
	return target, nil
}

func skinBaseWeighted(sh *nap.RestShape) bool {
	return spatialWeightedOutput(sh) && sh.Texturing != nil && len(sh.Texturing.Textures) != 0 &&
		sh.Texturing.Textures[0].Enabled && currentSingleBaseReader(sh)
}
