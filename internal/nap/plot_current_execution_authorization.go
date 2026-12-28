// SPDX-License-Identifier: MIT
package nap

func (s *CurrentTree) requirePlotBaseUpdate() (*currentPlotExecutionState, error) {
	if s == nil {
		return nil, unsupportedCurrent("Plot Base update has no execution tree")
	}
	state := s.plotExecution
	if state == nil || state.closed || state.tree != s || state.effectCall.active ||
		state.publication == nil || state.publication.tree == nil || state.publication.tree == s ||
		state.lineage == nil || state.lineage.source != state.publication.tree ||
		state.lineage.tree != s || state.lineage.animation == nil {
		return nil, unsupportedCurrent("Plot Base update requires its open exact execution and publication")
	}
	call := state.poseCall
	if call == nil || !call.baseUpdating || call.revision != state.revision {
		return nil, unsupportedCurrent("Plot Base update is outside its reached publication Update")
	}
	if call.failure != nil {
		return nil, call.failure
	}
	return state, nil
}

func (s *CurrentTree) requirePlotBaseUpdateAV(id int) error {
	if _, err := s.requirePlotBaseUpdate(); err != nil {
		return err
	}
	return s.requirePlotExecutionUpdateAV(id)
}
