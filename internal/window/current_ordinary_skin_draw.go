//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (l *Land) appendCurrentOrdinarySkinObject(pass *currentUnitDrawPass, tree *nap.CurrentTree, pose *nap.Pose, item nap.CurrentDrawObject, shape *nap.RestShape, handle *nap.CurrentSkinInstance, class int32, shift vec3, plotSize float32) error {
	return l.currentDrawContext(plotSize, shift).appendCurrentOrdinarySkinObject(pass, tree, pose, item, nap.CurrentCullProjection{}, shape, handle, class)
}

func (l *Land) appendCurrentDefaultSkinObject(pass *currentUnitDrawPass, tree *nap.CurrentTree, pose *nap.Pose, item nap.CurrentDrawObject, shape *nap.RestShape, handle *nap.CurrentSkinInstance, class int32, shift vec3, plotSize float32, unit, shadow bool) error {
	return l.currentDrawContext(plotSize, shift).appendCurrentDefaultSkinObject(pass, tree, pose, item, nap.CurrentCullProjection{}, shape, handle, class, unit, shadow)
}

func (l *Land) appendCurrentDefaultSkinOperands(pass *currentUnitDrawPass, inputs currentSkinCPUDrawOperands, tree *nap.CurrentTree, pose *nap.Pose, item nap.CurrentDrawObject, shape *nap.RestShape, borrow nap.CurrentGeometryDataDrawBorrow, skinBorrow nap.CurrentSkinRendererBorrow, class int32, shift vec3, plotSize float32, unit, shadow bool) error {
	return l.currentDrawContext(plotSize, shift).appendCurrentDefaultSkinOperands(pass, inputs, tree, pose, item, nap.CurrentCullProjection{}, shape, borrow, skinBorrow, class, unit, shadow)
}

func currentUnitDefaultSkinFailure(pass *currentUnitDrawPass, err error) (bool, error) {
	if currentRefusal(err) {
		pass.report.Partial = append(pass.report.Partial, err.Error())
		return false, nil
	}
	return false, err
}

func (l *Land) releaseCurrentSkinBinding(part *spatialPart) {
	l.window.releaseCurrentSkinBinding(part)
}

func (w *Window) releaseCurrentSkinBinding(part *spatialPart) {
	slot, points, normals := part.currentSkin, part.points, part.normalSource
	part.currentSkin = nil
	w.releaseCurrentPart(part)
	part.currentSkin, part.points, part.normalSource = slot, points, normals
}

func (w *Window) prepareOrdinarySkinSpatial(sh *nap.RestShape, part *spatialPart, slot int) error {
	s := part.currentSkin
	if s == nil || s.owner == nil || s.owner.pool == nil || s.owner.pool.w != w || part.resident != nil || part.currentParticle != nil || part.currentProgram != nil || part.auxLighting {
		return errors.New("ordinary CPU Skin binding lost its typed physical renderer")
	}
	if _, err := s.nativeData(); err != nil {
		return err
	}
	if sh.Shader != "" || sh.Bones == 0 || sh.Coordinates != nap.ShapeModelLocal ||
		len(part.points) != s.layout.VertexCount || len(part.normalSource) != s.layout.VertexCount ||
		(part.colors != nil && s.layout.FVF&0x40 == 0) ||
		(part.colors != nil && (len(part.colors) != s.layout.VertexCount || len(s.colors) != s.layout.VertexCount)) ||
		part.indices != nil || part.auxUV != nil ||
		part.tangentSource != nil || part.binormalSource != nil {
		return &nap.UnsupportedCurrent{Operation: "ordinary CPU Skin binding changed its actual P/N/[COLOR]/UV0 declaration"}
	}
	if slot >= 0 && (sh.Texturing == nil || slot >= len(sh.Texturing.Textures) || sh.Texturing.Textures[slot].UVSet != 0) {
		return &nap.UnsupportedCurrent{Operation: "ordinary CPU Skin BASE selected another physical UV stream"}
	}
	return nil
}
