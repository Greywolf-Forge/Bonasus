// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (h *Relief) AdvancePlotActorsWithReceivers(state *nap.PlotMetadata, tree *nap.CurrentTree, execution *nap.CurrentPlotExecution, seconds float32, host *PlotHostState, prepare func() error, receivers PlotAnimationReceivers) error {
	if host == nil {
		return errors.New("Plot Actor frame lacks its graphics Host snapshot")
	}
	return execution.AdvanceActors(state, tree, seconds, prepare, func(actor *nap.CurrentActor, event nap.CurrentAnimationEvent) error {
		return receivePlotAnimationEventWithReceivers(tree, actor, event, host, true, receivers)
	})
}

func (h *Relief) AdvancePlotBase(state *nap.PlotMetadata, tree *nap.CurrentTree, execution *nap.CurrentPlotExecution, seconds float32, host *PlotHostState, prepare func() error) error {
	if h == nil || host == nil {
		return errors.New("Plot base frame lacks its relief or graphics Host snapshot")
	}
	return execution.AdvanceBase(state, tree, seconds, host.AnimationDisabled, prepare, h.sampleCurrentTerrain)
}

func (h *Relief) AdvancePlotExecutionWithReceivers(state *nap.PlotMetadata, tree *nap.CurrentTree, execution *nap.CurrentPlotExecution, seconds float32, host *PlotHostState, receivers PlotAnimationReceivers) error {
	if host == nil {
		return errors.New("Plot frame lacks its graphics Host snapshot")
	}
	if !host.AnimationDisabled {
		if err := h.AdvancePlotActorsWithReceivers(state, tree, execution, seconds, host, nil, receivers); err != nil {
			return err
		}
	}
	return h.AdvancePlotBase(state, tree, execution, seconds, host, nil)
}
