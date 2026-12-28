// SPDX-License-Identifier: MIT
package nap

import "errors"

type plotCurrentPublication struct {
	tree *CurrentTree
}

type CurrentPlotExecution struct {
	state *currentPlotExecutionState
}

type currentPlotExecutionState struct {
	tree        *CurrentTree
	closed      bool
	effectCall  currentPlotEffectCall
	poseCall    *currentPlotPoseCall
	publication *plotCurrentPublication
	lineage     *currentCloneLineage
	revision    uint64
}

func (s *PlotMetadata) CloneCurrentExecution(clock *InlineTimeCache, runtime CurrentRuntimeSnapshotFactory) (*CurrentTree, *CurrentPlotExecution, error) {
	if !s.validMetadataTree() || s.phase != plotActorDone || s.publication == nil ||
		s.CurrentTree == nil || s.publication.tree != s.CurrentTree {
		return nil, nil, errors.New("Plot execution clone requires its completed SDK publication")
	}
	var lineage *currentCloneLineage
	tree, err := s.CurrentTree.cloneCurrent(clock, runtime, func(copy *currentCloneLineage) { lineage = copy })
	if err != nil {
		return nil, nil, err
	}
	if lineage == nil || lineage.source != s.CurrentTree || lineage.tree != tree {
		return nil, nil, errors.New("Plot execution lost its completed Clone correspondence")
	}
	state := &currentPlotExecutionState{tree: tree, publication: s.publication, lineage: lineage}
	tree.plotExecution = state
	for _, node := range tree.nodes {

		if node.legacyParticle() && node.record.Type != "NiParticleMeshes" && node.geometryObserved != nil && node.geometryObserved.legacyParticles != nil {
			node.geometryObserved.legacyParticles.execution = state
		}
	}
	return tree, &CurrentPlotExecution{state: state}, nil
}

func (s *CurrentTree) requirePlotExecutionUpdateAV(id int) error {
	state := s.plotExecution
	if state == nil || state.closed || state.tree != s || state.effectCall.active ||
		state.publication == nil || state.publication.tree == nil ||
		state.lineage == nil || state.lineage.source != state.publication.tree ||
		state.lineage.tree != s || state.lineage.animation == nil {
		return unsupportedCurrent("Plot inline update requires its open exact execution and publication")
	}
	published := state.publication.tree
	if published == s || !published.valid(id) || !s.valid(id) {
		return unsupportedCurrent("Plot inline update has no corresponding publication AV")
	}
	original, node := published.nodes[id], s.nodes[id]

	if !currentPlotEffectAV(original) || !currentPlotEffectAV(node) ||
		state.lineage.animation.avs[original] != node ||
		original.origin == nil || original.origin.tree != published || original.origin.sourceRoot != nil ||
		node.origin == nil || node.origin.tree != s || node.origin.sourceRoot != nil ||
		!node.origin.physicalSource || state.lineage.origins[original.origin] != node.origin ||
		node.geometry != nil || node.geometryProperties != nil {
		return unsupportedCurrent("Plot inline update requires its exact detached AV allocation")
	}
	return nil
}

func (p *CurrentPlotExecution) Close() {
	if p != nil && p.state != nil {
		p.state.closed = true
		p.state.tree = nil
		p.state.effectCall = currentPlotEffectCall{}
		p.state.poseCall = nil
		p.state.publication, p.state.lineage = nil, nil
	}
}

func (p *CurrentPlotExecution) PrepareDrawTexture(tree *CurrentTree, view CurrentView, object, slot int) error {
	if p == nil || p.state == nil || p.state.closed || tree == nil || p.state.tree != tree {
		return unsupportedCurrent("Plot texture preparation requires its open execution capability and exact tree")
	}
	root, err := tree.currentDrawRoot(view.Root)
	if err != nil {
		return err
	}
	if !tree.valid(object) || view.Import < 0 || view.Import >= len(tree.imports) ||
		view.Space >= 0 && !tree.valid(view.Space) {
		return unsupportedCurrent("Plot texture preparation requires a valid draw object/import/frame")
	}
	node := tree.nodes[object]
	if !node.effectSnapshot || node.effectLifetime != nil || node.geometry != nil || node.geometryProperties != nil ||
		node.shape == nil && !node.particle() || node.currentDrawImport() != tree.imports[view.Import] || !tree.VisibleFrom(root, object) {
		return unsupportedCurrent("Plot texture preparation requires its reached detached draw object")
	}
	if node.unitProperties == nil || !node.unitProperties.prepared || node.unitProperties.physical {
		return unsupportedCurrent("Plot texture preparation lacks its prepared copied Properties")
	}
	ref := node.unitProperties.reached(unitTexturing)
	if ref.origin == nil || ref.origin.tree != tree || ref.origin.sourceRoot != nil ||
		ref.origin.controls == nil || ref.origin.controls.Pose == nil ||
		ref.generated != nil || ref.observation != nil || ref.propertyPointer != nil || ref.texturingPointer != nil {
		return unsupportedCurrent("Plot texture preparation requires its copied import Texturing bank")
	}
	texturing, err := ref.texturing()
	if err != nil {
		return err
	}
	if texturing == nil || texturing != ref.origin.controls.Pose.textures[ref.record] ||
		texturing.current != nil || slot < 0 || slot >= len(texturing.Textures) {
		return unsupportedCurrent("Plot texture preparation has no selected copied Map")
	}
	mapping := &texturing.Textures[slot]
	if err := ref.origin.controls.requireTextureSnapshotDescriptor(mapping); err != nil {
		return err
	}
	if !mapping.Enabled || mapping.currentSource != nil || mapping.Transform.current.owner != nil {
		return unsupportedCurrent("Plot texture preparation requires its detached selected Map")
	}
	if !mapping.HasTransform {
		return nil
	}
	_, err = mapping.Transform.GetCurrentTextureMatrix()
	return err
}
