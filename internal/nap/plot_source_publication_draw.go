// SPDX-License-Identifier: MIT
package nap

import "fmt"

func (s *PlotMetadata) checkPlotSourceDrawPublication() error {
	if !s.validMetadataTree() || s.sourceOwner != s || s.source != nil || s.publication != nil ||
		s.phase != plotActorDone || s.deform.active || s.CurrentTree.observation ||
		s.sourceLineage != nil && (s.sourceLineage.busy || s.sourceLineage.failed != nil) ||
		!s.valid(s.root) {
		return unsupportedCurrent("Plot SOURCE publication requires its completed physical metadata")
	}
	life, err := currentAVLifetimeOf(s.nodes[s.root])
	if err != nil {
		return err
	}
	if life.terminal || life.retired || currentAVNamespace(s.nodes[s.root]) != s.CurrentTree {
		return unsupportedCurrent("Plot SOURCE publication requires its actual live root namespace")
	}
	return nil
}

func capturePlotSourceGeometryPublication(sourceTree, targetTree *CurrentTree, object int,
	source, copy *plotCurrentAV, admission error) *plotGeometryDrawBinding {
	out := &plotGeometryDrawBinding{object: object}
	if admission != nil {
		out.err = admission
		return out
	}
	out.err = capturePlotSourceGeometryPublicationInto(sourceTree, targetTree, object, source, copy, out)
	if out.err != nil {
		path, record, identity := "", int64(-1), CurrentImportIdentity{}
		if source != nil {
			if source.record != nil {
				record = int64(source.record.Index)
			}
			if source.origin != nil {
				identity = source.origin.Identity()
				if source.origin.rig != nil {
					path = source.origin.rig.sourcePath
				}
			}
		}
		out.err = fmt.Errorf("Plot SOURCE publication object=%d import=%p source=%q record=%d: %w",
			object, identity.marker, path, record, out.err)
	}
	return out
}

func capturePlotSourceGeometryPublicationInto(sourceTree, targetTree *CurrentTree, object int,
	source, copy *plotCurrentAV, out *plotGeometryDrawBinding) error {
	if sourceTree == nil || sourceTree.observation || targetTree == nil || !targetTree.observation ||
		!sourceTree.valid(object) || sourceTree.nodes[object] != source ||
		!targetTree.valid(object) || targetTree.nodes[object] != copy ||
		source.effectSnapshot || source.replaced ||
		source.geometry == nil || source.origin == nil ||
		source.origin.tree != sourceTree || !source.origin.physicalSource ||
		source.currentDrawImport() != source.origin || source.origin.rig == nil ||
		source.origin.Identity().IsNull() {
		return unsupportedCurrent("Plot SOURCE publication has no actual ordinary SOURCE Geometry")
	}
	life, err := currentAVLifetimeOf(source)
	if err != nil {
		return err
	}
	if life.terminal || life.retired || currentAVNamespace(source) != sourceTree {
		return unsupportedCurrent("Plot SOURCE publication lost its live Geometry namespace")
	}
	if !copy.effectSnapshot || copy.effectLifetime != nil || copy.geometry != nil ||
		copy.geometryProperties != nil || copy.origin == nil || copy.origin.tree != targetTree ||
		copy.origin.sourceRoot != nil || copy.origin.Identity() != source.origin.Identity() {
		return unsupportedCurrent("Plot SOURCE publication lost its exact detached AV correspondence")
	}
	family, err := classifyCurrentPhysicalGeometry(sourceTree, source)
	if err != nil {
		return err
	}
	out.family = family
	if family == CurrentRigidDrawParticles {
		if !copy.particle() || source.geometry.particleData == nil {
			return unsupportedCurrent("Plot SOURCE particle lost its System or physical B4")
		}
		ref := source.geometry.particleData.Borrow()
		data, err := ref.DrawBorrow()
		if err != nil {
			return err
		}
		capacity, err := ref.Maximum()
		if err != nil {
			return err
		}
		out.particle = &plotParticleDrawBinding{data: data, capacity: capacity}
		out.identity = source.origin.Identity()
		out.geometry, err = borrowCurrentGeometryDraw(source)
		return err
	}
	if family == CurrentRigidDrawLegacyParticles {
		data := source.geometry.data
		if source.record.Type == "NiParticleMeshes" || data == nil || data.legacyParticles == nil ||
			copy.geometryObserved == nil || copy.geometryObserved.rendererSource != data {
			return unsupportedCurrent("Plot SOURCE old particles lost their physical Data")
		}
		if out.data, err = data.DrawBorrow(); err != nil {
			return err
		}
		out.identity = source.origin.Identity()
		out.geometry, err = borrowCurrentGeometryDraw(source)
		return err
	}
	if source.shape == nil || copy.shape == nil {
		return unsupportedCurrent("Plot SOURCE publication lost its triangle Shape")
	}
	switch family {
	case CurrentRigidDrawSource, CurrentRigidDrawNamed:
		if source.skin != nil || source.geometry.skin != nil || source.geometry.skinPendingRetain || copy.shape.Bones != 0 {
			return unsupportedCurrent("Plot SOURCE publication requires actual NULL Geometry B8")
		}
	case CurrentRigidDrawDefaultSkin, CurrentRigidDrawSkin:
		out.skin, err = capturePlotSkinDrawBinding(sourceTree, targetTree, source, copy)
		if err != nil {
			return err
		}
	default:
		return unsupportedCurrent("Plot SOURCE publication requires a qualified rigid or Skin family")
	}
	shader, err := sourceTree.GeometryShader(object)
	if err != nil {
		return err
	}
	if source.shader != shader || copy.shader != shader || copy.shape.currentShader != shader {
		return unsupportedCurrent("Plot SOURCE publication changed its actual BC correspondence")
	}
	if family == CurrentRigidDrawSkin || family == CurrentRigidDrawNamed {
		if shader == nil {
			return unsupportedCurrent("Plot SOURCE named publication requires actual Geometry BC")
		}
	} else if shader != nil || family == CurrentRigidDrawSource && copy.shape.Shader != "" {
		return unsupportedCurrent("Plot SOURCE publication requires actual NULL Geometry BC")
	}
	out.shader = shader
	data := source.geometry.data
	if data == nil || data.current == nil || data.snapshot || !data.hasValue() ||
		source.shape.currentData != data {
		return unsupportedCurrent("Plot SOURCE publication lacks its physical owning Data")
	}
	if family == CurrentRigidDrawSource {
		if _, err = data.SourceAllocation(); err != nil {
			return err
		}
	}
	frozen := copy.shape.currentData
	if frozen == nil || !frozen.snapshot || frozen.rendererSource != data ||
		frozen.allocation != data.allocation || family == CurrentRigidDrawSource && frozen.private {
		return unsupportedCurrent("Plot SOURCE publication changed its frozen Data correspondence")
	}
	out.data, err = data.DrawBorrow()
	if err != nil {
		return err
	}

	out.geometry, err = borrowCurrentGeometryDraw(source)
	if err != nil {
		return err
	}
	out.identity = source.origin.Identity()
	return nil
}

func (p *CurrentPlotExecution) CapturePlotSourceRigidDraw(publication *PlotMetadata, tree *CurrentTree,
	item CurrentDrawObject, eye NIFVec3, basis NIFMatrix3Raw) (*CurrentRigidDrawObservation, error) {
	node, data, proof, err := p.capturePlotSourceDrawHeader(publication, tree, item, CurrentRigidDrawSource)
	if err != nil {
		return nil, err
	}
	out, err := capturePlotPreparedObservation(tree, item, node, data, proof, eye, basis, nil)
	if err != nil {
		return nil, err
	}
	return &CurrentRigidDrawObservation{currentDrawObservation: out}, nil
}

func (p *CurrentPlotExecution) capturePlotSourceDrawHeader(publication *PlotMetadata, tree *CurrentTree,
	item CurrentDrawObject, expected CurrentRigidDrawClass) (*plotCurrentAV, *CurrentGeometryData, *plotGeometryDrawBinding, error) {
	if p == nil || p.state == nil || p.state.closed || tree == nil || p.state.tree != tree ||
		publication == nil || !publication.validMetadataTree() || publication.phase != plotActorDone ||
		publication.publication == nil || publication.publication.tree != publication.CurrentTree ||
		p.state.publication != publication.publication || p.state.lineage == nil ||
		p.state.lineage.source != publication.CurrentTree || p.state.lineage.tree != tree ||
		p.state.lineage.animation == nil || p.state.effectCall.active {
		return nil, nil, nil, unsupportedCurrent("Plot SOURCE DRAW requires its exact open execution/publication")
	}
	if item.LegacyParticle != (expected == CurrentRigidDrawLegacyParticles) || !item.cull.IsZero() ||
		!tree.valid(item.Object) || !publication.CurrentTree.valid(item.Object) {
		return nil, nil, nil, unsupportedCurrent("Plot SOURCE DRAW requires its reached ordinary Geometry occurrence")
	}
	node := tree.nodes[item.Object]
	original := publication.CurrentTree.nodes[item.Object]
	proof := original.plotSourceDraw
	if proof == nil || proof.object != item.Object {
		return nil, nil, nil, unsupportedCurrent("Plot SOURCE DRAW has no physical publication proof")
	}
	if proof.err != nil {
		return nil, nil, nil, proof.err
	}
	if expected != 0 && proof.family != expected {
		return nil, nil, nil, unsupportedCurrent("Plot SOURCE DRAW requires its published NULL B8/BC profile")
	}
	if err := proof.geometry.Admit(); err != nil {
		return nil, nil, nil, err
	}
	if (proof.family == CurrentRigidDrawParticles) != item.Particle {
		return nil, nil, nil, unsupportedCurrent("Plot SOURCE DRAW changed its published System family")
	}
	if !item.Particle {
		if err := proof.data.Admit(); err != nil {
			return nil, nil, nil, err
		}
	}
	if p.state.lineage.animation.avs[original] != node || node.plotSourceDraw != proof ||
		!node.effectSnapshot || node.effectLifetime != nil || node.geometry != nil ||
		node.geometryProperties != nil || node.replaced || node.origin == nil ||
		original.origin == nil || original.origin.tree != publication.CurrentTree ||
		original.origin.sourceRoot != nil || !original.origin.physicalSource ||
		p.state.lineage.origins[original.origin] != node.origin || node.origin.tree != tree ||
		node.origin.sourceRoot != nil || !node.origin.physicalSource ||
		node.currentDrawImport() != node.origin || node.origin.rig == nil ||
		node.origin.Identity() != proof.identity || item.Source != node.origin.rig.sourcePath {
		return nil, nil, nil, unsupportedCurrent("Plot SOURCE DRAW lost its detached exact Clone correspondence")
	}
	if item.Particle {
		if proof.particle == nil || !node.particle() || !original.particle() ||
			node.source != original.source || node.occurrence != original.occurrence {
			return nil, nil, nil, unsupportedCurrent("Plot SOURCE DRAW lost its copied System")
		}
		return node, nil, proof, nil
	}
	if item.LegacyParticle {
		data := node.geometryObserved
		if !node.legacyParticle() || !original.legacyParticle() || node.source != original.source ||
			node.occurrence != original.occurrence || data == nil || data.rendererSource != proof.data.data {
			return nil, nil, nil, unsupportedCurrent("Plot SOURCE DRAW lost its copied old particles")
		}
		return node, data, proof, nil
	}
	if original.shape == nil || node.shape == nil || node.shader != proof.shader || original.shader != proof.shader ||
		node.shape.currentShader != proof.shader || original.shape.currentShader != proof.shader {
		return nil, nil, nil, unsupportedCurrent("Plot SOURCE DRAW changed its published BC correspondence")
	}
	if proof.skin == nil {
		plain := proof.family == CurrentRigidDrawSource && node.shape.Shader == "" && node.shader == nil
		named := proof.family == CurrentRigidDrawNamed && node.shader != nil
		if !plain && !named || node.skin != nil || original.skin != nil || node.shape.Bones != 0 {
			return nil, nil, nil, unsupportedCurrent("Plot SOURCE DRAW requires its published NULL B8/BC profile")
		}
	} else {
		if proof.family != CurrentRigidDrawDefaultSkin && proof.family != CurrentRigidDrawSkin ||
			!proof.skin.matchesExecution(publication.CurrentTree, tree, original, node) {
			return nil, nil, nil, unsupportedCurrent("Plot SOURCE DRAW changed its detached Skin/Data/Partition correspondence")
		}
	}
	data := node.shape.currentData
	if data == nil || !data.snapshot || data.rendererSource != proof.data.data ||
		data.allocation != proof.data.data.allocation ||
		original.shape.currentData == nil ||
		original.shape.currentData.rendererSource != proof.data.data ||
		original.shape.currentData.allocation != data.allocation {
		return nil, nil, nil, unsupportedCurrent("Plot SOURCE DRAW changed its frozen physical Data")
	}
	if proof.family == CurrentRigidDrawSource {
		if _, err := data.SourceAllocation(); err != nil {
			return nil, nil, nil, err
		}
	}
	return node, data, proof, nil
}
