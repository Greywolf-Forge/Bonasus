// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type CurrentActorGraphChange struct {
	publication   *plotCurrentPublication
	view          CurrentActorView
	before, after uint64
	delta         *currentActorSelectDelta
}

func (p *PlotMetadata) CaptureActorChange(live *CurrentTree, publication *PlotMetadata, view CurrentActorView,
	selectCall func(*CurrentActor) error) (*CurrentActorGraphChange, error) {
	if p == nil || p.sourceOwner != p || !p.validMetadataTree() || p.phase != plotActorDone ||
		p.CurrentTree != live || live == nil || p.publication != nil || publication == nil ||
		!publication.validMetadataTree() || publication.phase != plotActorDone || publication.publication == nil ||
		publication.publication.tree != publication.CurrentTree || selectCall == nil {
		return nil, unsupportedCurrent("Plot Select capture requires its exact completed SOURCE and active publication")
	}
	line := p.sourceLineage
	if line == nil || line.owner != p || line.publication != publication.publication || line.copy == nil ||
		line.copy.source != live || line.copy.tree != publication.CurrentTree || line.busy || line.failed != nil ||
		line.revision == ^uint64(0) {
		return nil, unsupportedCurrent("Plot Select capture lacks its open exact publication lineage")
	}
	actor, err := view.Resolve(live)
	if err != nil {
		return nil, err
	}
	if err = actor.requireRetainedSelectGraph(live); err != nil {
		return nil, err
	}
	for _, other := range live.actors {
		if other == nil || other.advancing || other.selectStores != nil {
			return nil, unsupportedCurrent("Plot Select capture overlaps an Actor execution or another capture")
		}
	}
	before, err := newCurrentActorSelectBefore(actor, line.copy)
	if err != nil {
		return nil, err
	}
	stores := newCurrentActorSelectStores()
	line.busy = true

	line.failed = errors.New("Plot Select caller reached without a completed frozen change")
	actor.selectStores = stores
	defer func() { actor.selectStores = nil; line.busy = false }()
	if err = selectCall(actor); err != nil {
		line.failed = fmt.Errorf("Plot Select caller preserved its reached SOURCE prefix: %w", err)
		return nil, line.failed
	}
	if p.sourceLineage != line || p.CurrentTree != live {
		return nil, line.failed
	}
	resolved, err := view.Resolve(live)
	if err != nil || resolved != actor {
		line.failed = errors.Join(unsupportedCurrent("Plot Select changed its Actor identity"), err)
		return nil, line.failed
	}
	if err = actor.requireRetainedSelectGraph(live); err != nil {
		line.failed = fmt.Errorf("Plot Select completed caller has an incomplete physical graph: %w", err)
		return nil, line.failed
	}
	raw, err := before.finish(stores)
	if err != nil {
		line.failed = fmt.Errorf("Plot Select completed prefix exceeds its retained graph scope: %w", err)
		return nil, line.failed
	}
	frozen, staged, err := raw.rebase(line.copy)
	if err != nil {
		line.failed = fmt.Errorf("Plot Select completed prefix could not be frozen: %w", err)
		return nil, line.failed
	}
	change := &CurrentActorGraphChange{publication: line.publication, view: view,
		before: line.revision, after: line.revision + 1, delta: frozen}
	line.copy, line.revision, line.failed = staged, change.after, nil
	return change, nil
}

func (p *CurrentPlotExecution) ApplyActorChange(tree *CurrentTree, change *CurrentActorGraphChange) error {
	if p == nil || p.state == nil || p.state.closed || tree == nil || p.state.tree != tree ||
		change == nil || change.delta == nil || change.publication == nil || p.state.publication != change.publication ||
		p.state.lineage == nil || p.state.lineage.source != change.publication.tree ||
		p.state.lineage.tree != tree || p.state.revision != change.before ||
		change.after != change.before+1 || change.after == 0 || p.state.effectCall.active || p.state.poseCall != nil {
		return unsupportedCurrent("Plot graph apply requires its open exact execution and next publication revision")
	}
	for _, actor := range tree.actors {
		if actor == nil || actor.advancing || actor.selectStores != nil {
			return unsupportedCurrent("Plot graph apply overlaps an Actor execution")
		}
	}
	actor, err := change.view.Resolve(tree)
	if err != nil {
		return err
	}
	graph := p.state.lineage.animation.actorGraphs[change.delta.actor]
	if graph == nil || graph.actor != actor {
		return unsupportedCurrent("Plot graph apply lost its actual Actor Clone correspondence")
	}
	staged, lineage, err := change.delta.rebase(p.state.lineage)
	if err != nil {
		return err
	}
	if err = staged.requireApply(actor); err != nil {
		return err
	}
	staged.apply()
	p.state.lineage, p.state.revision = lineage, change.after
	return nil
}
