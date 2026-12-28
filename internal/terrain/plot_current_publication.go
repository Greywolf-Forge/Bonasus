// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (s *PlotCurrentBuilder) SnapshotCurrent(source *PlotCurrent, clone func(*nap.CurrentTree) (*nap.CurrentTree, error)) (*PlotCurrent, error) {
	if s == nil || !s.finished || s.resetting || s.retiring || s.pending != nil ||
		source == nil || source.Parent != s.parentState || source.Ground != s.groundState {
		return nil, errors.New("Plot publication requires its exact completed builder")
	}
	parent, err := source.Parent.Snapshot(clone)
	if err != nil {
		return nil, err
	}
	ground, err := source.Ground.Snapshot(clone)
	if err != nil {
		return nil, err
	}
	bonus, err := source.Parent.PublishedAVView(parent, s.bonusSwitch)
	if err != nil {
		return nil, err
	}
	improvement, err := source.Parent.PublishedAVView(parent, s.improvementSwitch)
	if err != nil {
		return nil, err
	}
	return &PlotCurrent{Parent: parent, Ground: ground, bonusSwitch: bonus, improvementSwitch: improvement}, nil
}

func (s *PlotCurrent) SelectFrozen(tree *nap.CurrentTree, execution *nap.CurrentPlotExecution, frozen bool) error {
	if s == nil {
		return errors.New("Plot Freeze lacks its immutable publication")
	}
	return execution.SelectFrozen(s.Parent, tree, s.bonusSwitch, s.improvementSwitch, frozen)
}
