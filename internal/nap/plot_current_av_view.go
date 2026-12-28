// SPDX-License-Identifier: MIT
package nap

type CurrentPlotAVView struct {
	publication *plotCurrentPublication
	node        *plotCurrentAV
}

func (s *PlotMetadata) PublishedAVView(publication *PlotMetadata, reference CurrentAVReference) (CurrentPlotAVView, error) {
	if s == nil || s.sourceOwner != s || !s.validMetadataTree() || s.phase != plotActorDone ||
		s.publication != nil || !publication.validMetadataTree() || publication.phase != plotActorDone ||
		publication.publication == nil || publication.publication.tree != publication.CurrentTree {
		return CurrentPlotAVView{}, unsupportedCurrent("Plot AV publication requires its exact completed SOURCE and publication")
	}
	line := s.sourceLineage
	if line == nil || line.owner != s || line.publication != publication.publication ||
		line.copy == nil || line.copy.source != s.CurrentTree || line.copy.tree != publication.CurrentTree ||
		line.copy.animation == nil || line.busy || line.failed != nil {
		return CurrentPlotAVView{}, unsupportedCurrent("Plot AV publication lacks its completed Clone correspondence")
	}
	view := CurrentPlotAVView{publication: publication.publication}
	if reference.IsNull() {
		return view, nil
	}
	tree, _, err := reference.Resolve()
	if err != nil {
		return CurrentPlotAVView{}, err
	}
	if tree != s.CurrentTree {
		return CurrentPlotAVView{}, unsupportedCurrent("Plot AV publication received a foreign physical reference")
	}
	view.node = line.copy.animation.avs[reference.node]
	if _, err := currentPlotDetachedAV(publication.CurrentTree, view.node); err != nil {
		return CurrentPlotAVView{}, err
	}
	return view, nil
}

func currentPlotDetachedAV(tree *CurrentTree, node *plotCurrentAV) (int, error) {
	if tree != nil && currentPlotEffectAV(node) {
		for object, candidate := range tree.nodes {
			if candidate == node && tree.valid(object) {
				return object, nil
			}
		}
	}
	return -1, unsupportedCurrent("Plot AV has no exact detached allocation in this tree")
}

func (p *CurrentPlotExecution) requirePublication(publication *PlotMetadata, tree *CurrentTree) (*currentPlotExecutionState, error) {
	if p == nil || p.state == nil || p.state.closed || tree == nil || p.state.tree != tree ||
		!publication.validMetadataTree() || publication.phase != plotActorDone ||
		publication.publication == nil || publication.publication.tree != publication.CurrentTree ||
		p.state.publication != publication.publication || p.state.lineage == nil ||
		p.state.lineage.source != publication.CurrentTree || p.state.lineage.tree != tree ||
		p.state.lineage.animation == nil {
		return nil, unsupportedCurrent("Plot operation requires its open exact execution and completed publication")
	}
	return p.state, nil
}

func (s *currentPlotExecutionState) requireIdleActors() error {
	if s.poseCall != nil {
		return unsupportedCurrent("Plot operation overlaps its reached POSE continuation")
	}
	if s.effectCall.active {
		return unsupportedCurrent("Plot operation overlaps its reached EFFECT callback")
	}
	for _, actor := range s.tree.actors {
		if actor == nil || actor.advancing || actor.selectStores != nil {
			return unsupportedCurrent("Plot operation overlaps an Actor execution or Select capture")
		}
	}
	return nil
}

func (s *currentPlotExecutionState) resolveAV(view CurrentPlotAVView) (int, error) {
	if view.publication == nil || view.publication != s.publication {
		return -1, unsupportedCurrent("Plot AV view belongs to another publication")
	}
	if view.node == nil {
		return -1, nil
	}
	if _, err := currentPlotDetachedAV(s.publication.tree, view.node); err != nil {
		return -1, err
	}
	return currentPlotDetachedAV(s.tree, s.lineage.animation.avs[view.node])
}

func (p *CurrentPlotExecution) SelectFrozen(publication *PlotMetadata, tree *CurrentTree, bonus, improvement CurrentPlotAVView, frozen bool) error {
	state, err := p.requirePublication(publication, tree)
	if err != nil {
		return err
	}
	if err := state.requireIdleActors(); err != nil {
		return err
	}
	for _, view := range [...]CurrentPlotAVView{bonus, improvement} {
		object, err := state.resolveAV(view)
		if err != nil {
			return err
		}
		if object < 0 {
			continue
		}
		if err := tree.SelectFrozen(object, frozen); err != nil {
			return err
		}
	}
	return nil
}

func (p *CurrentPlotExecution) RootWorldTranslation(publication *PlotMetadata, tree *CurrentTree) ([3]float32, error) {
	state, err := p.requirePublication(publication, tree)
	if err != nil {
		return [3]float32{}, err
	}
	if err := state.requireIdleActors(); err != nil {
		return [3]float32{}, err
	}
	world, err := tree.World(tree.Root())
	return world.Translation, err
}
