// SPDX-License-Identifier: MIT
package nap

type CurrentBoolTimelineState struct {
	PreviousCursor int
	LastRaw        byte
}

func observeCurrentBoolInput(state *currentBoolState) *CurrentBoolInputState {
	if state == nil {
		return nil
	}
	out := &CurrentBoolInputState{Value: state.value, Cursor: state.key, Last: state.last}
	if state.timeline {
		out.Timeline = &CurrentBoolTimelineState{PreviousCursor: state.previousKey, LastRaw: state.lastRaw}
	}
	return out
}
