// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentRigidDrawClass uint8

const (
	CurrentRigidDrawSource CurrentRigidDrawClass = iota + 1
	CurrentRigidDrawSkin
	CurrentRigidDrawNamed
	CurrentRigidDrawParticles
	CurrentRigidDrawGenerated

	CurrentRigidDrawDefaultSkin

	CurrentRigidDrawCommonContour

	CurrentRigidDrawLegacyParticles
)

func (s *CurrentTree) ClassifyCurrentRigidDraw(item CurrentDrawObject) (CurrentRigidDrawClass, error) {
	if s == nil || !s.valid(item.Object) {
		return 0, errors.New("rigid draw classification requires its reached occurrence")
	}
	root, err := item.View.Root, error(nil)
	if item.cull.IsZero() {
		root, err = s.currentDrawRoot(item.View.Root)
	} else {
		err = item.cull.validateItem(s, item)
	}
	if err != nil {
		return 0, err
	}
	if item.View.Import == -1 {
		if item.View.Space != -1 || item.Source != "" || item.Particle || item.LegacyParticle ||
			item.cull.IsZero() && !s.VisibleFrom(root, item.Object) {
			return 0, errors.New("generated draw classification changed its reached occurrence")
		}
		if _, _, err := s.generatedTriangleGeometry(item.Object); err != nil {
			return 0, err
		}
		return CurrentRigidDrawGenerated, nil
	}
	if item.View.Import < 0 || item.View.Import >= len(s.imports) ||
		item.View.Space >= 0 && !s.valid(item.View.Space) {
		return 0, errors.New("rigid draw classification has an invalid import/frame")
	}
	node := s.nodes[item.Object]
	life, err := currentAVLifetimeOf(node)
	if err != nil {
		return 0, err
	}
	if life.terminal || node.geometry == nil || currentAVNamespace(node) != s {
		return 0, unsupportedCurrent("rigid draw classification lacks its live physical Geometry")
	}
	origin := node.currentDrawImport()
	if origin == nil || origin != s.imports[item.View.Import] || origin.tree != s ||
		origin.rig == nil || origin.Identity().IsNull() || item.Source != origin.rig.sourcePath ||
		item.cull.IsZero() && !s.VisibleFrom(root, item.Object) || item.Particle != node.particle() || item.LegacyParticle != node.legacyParticle() {
		return 0, errors.New("rigid draw classification changed its reached view/source occurrence")
	}
	return classifyCurrentPhysicalGeometry(s, node)
}

func classifyCurrentPhysicalGeometry(s *CurrentTree, node *plotCurrentAV) (CurrentRigidDrawClass, error) {
	if node.record != nil && node.record.Type == "NiParticleMeshes" {
		return 0, unsupportedCurrent("legacy Mesh draw classification requires its separately qualified renderer")
	}
	if node.particle() {
		return CurrentRigidDrawParticles, nil
	}
	if node.legacyParticle() {
		return CurrentRigidDrawLegacyParticles, nil
	}
	if !isShaderGeometry(node.record) || node.shape == nil {
		return 0, unsupportedCurrent("rigid draw classification has no known triangle Geometry")
	}

	if node.geometry.skinPendingRetain {
		return 0, unsupportedCurrent("rigid draw classification reached pending Geometry B8 ownership")
	}
	if node.geometry.skin != nil {
		if node.origin != nil && node.shader == nil {
			if node.skin == nil || node.geometry.skin.identity != node.skin || s.skins[node.skin] != node.geometry.skin {
				return 0, unsupportedCurrent("default Skin draw classification lost its physical B8 alias/bank")
			}
			return CurrentRigidDrawDefaultSkin, nil
		}
		return CurrentRigidDrawSkin, nil
	}
	if node.skin != nil {
		return 0, unsupportedCurrent("rigid draw classification has no physical owner for its Skin alias")
	}

	if node.shader != nil {
		return CurrentRigidDrawNamed, nil
	}
	if node.origin != nil {
		return CurrentRigidDrawSource, nil
	}

	data := node.geometry.data
	if node.drawOrigin == nil || data == nil || node.shape.currentData != data {
		return 0, unsupportedCurrent("rigid draw classification lacks its generated Geometry Data association")
	}
	if err := data.live(); err != nil {
		return 0, err
	}
	if !data.current.loaded || (data.current.kind != "NiTriShapeData" && data.current.kind != "NiTriStripsData") {
		return 0, unsupportedCurrent("rigid draw classification lacks its completed generated Data constructor")
	}
	if data.current.commonContour {
		return CurrentRigidDrawCommonContour, nil
	}
	return CurrentRigidDrawGenerated, nil
}
