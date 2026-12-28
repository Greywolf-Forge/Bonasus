// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *CurrentTree) SurfaceForParticleDrawObject(view CurrentView, object int) (RestShape, error) {
	node, err := s.currentParticleDrawSurfaceNode(view, object)
	if err != nil {
		return RestShape{}, err
	}
	return s.surfaceForCurrentPhysicalParticle(node, object)
}

func (s *CurrentTree) surfaceForCurrentPhysicalParticle(node *plotCurrentAV, object int) (RestShape, error) {

	shapes := [1]RestShape{{
		Object: uint32(object), Name: node.record.Name, Shader: node.record.Shader,
		ShaderImplementation: node.record.MaterialExtra,
		materialID:           -1, texturingID: -1,
		currentShader: node.shader, currentShaderState: s.shaders[node.shader],
	}}
	var textureFiles [][]string
	if err := projectCurrentDrawProperties(s, shapes[:], &textureFiles); err != nil {
		return RestShape{}, err
	}
	return shapes[0], nil
}

func (s *CurrentTree) currentParticleDrawSurfaceNode(view CurrentView, object int) (*plotCurrentAV, error) {
	root, err := s.currentDrawRoot(view.Root)
	if err != nil {
		return nil, err
	}
	if !s.valid(object) || view.Import < 0 || view.Import >= len(s.imports) ||
		view.Space >= 0 && !s.valid(view.Space) {
		return nil, errors.New("particle surface requires a valid CURRENT object/import/frame")
	}
	node := s.nodes[object]
	if (!node.particle() && !node.legacyParticle()) || node.currentDrawImport() != s.imports[view.Import] || !s.VisibleFrom(root, object) {
		return nil, errors.New("particle surface requires its reached visible Particle/import")
	}
	if !node.effectSnapshot && (node.effectLifetime == nil || node.effectLifetime.terminal || node.effectLifetime.retired || node.geometry == nil) {
		return nil, unsupportedCurrent("particle surface requires its live physical Geometry constructor")
	}
	if node.unitProperties == nil || !node.unitProperties.prepared {
		return nil, unsupportedCurrent("particle surface AV %d has no reached physical Properties observation", object)
	}
	return node, nil
}

func (s *CurrentTree) PrepareParticleDrawTexture(view CurrentView, object, slot int) error {
	node, err := s.currentParticleDrawSurfaceNode(view, object)
	if err != nil {
		return err
	}
	if node.effectSnapshot {
		return unsupportedCurrent("Particle texture preparation requires live CURRENT, not a draw snapshot")
	}
	ref := node.unitProperties.reached(unitTexturing)
	physical := ref.physicalProperty()
	if physical == nil || physical.terminal || physical.texturing == nil {
		return unsupportedCurrent("Particle texture preparation lacks its actual AC Texturing owner")
	}
	texturing, err := ref.texturing()
	if err != nil {
		return err
	}
	if texturing != physical.texturing || slot < 0 || slot >= len(texturing.Textures) {
		return unsupportedCurrent("Particle texture preparation has no selected physical Map")
	}
	mapping := &texturing.Textures[slot]
	if !mapping.Enabled || mapping.currentMap == nil || mapping.currentMap.terminal {
		return unsupportedCurrent("Particle texture preparation requires its live selected Map")
	}
	if !mapping.HasTransform {
		return nil
	}
	if mapping.Transform.current.owner != mapping.currentMap {
		return unsupportedCurrent("Particle texture transform lost its physical Map owner")
	}
	_, err = mapping.Transform.GetCurrentTextureMatrix()
	return err
}
