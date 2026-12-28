// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"errors"
)

func (v *CurrentAnimationWrapper) CapturePlotSequenceChange(source, publication *nap.PlotMetadata,
	view nap.CurrentActorView, id uint16, registerEvents bool) (bool, *nap.CurrentActorGraphChange, error) {
	result, err := v.CapturePlotSequenceChangeResult(source, publication, view, id, registerEvents)
	return result.Selected, result.Change, err
}

type CurrentPlotSequenceChangeResult struct {
	Reached, Completed, Selected bool
	Change                       *nap.CurrentActorGraphChange
}

func (v *CurrentAnimationWrapper) CapturePlotSequenceChangeResult(source, publication *nap.PlotMetadata,
	view nap.CurrentActorView, id uint16, registerEvents bool) (result CurrentPlotSequenceChangeResult, err error) {
	if err = v.requireSequenceCaller(); err != nil {
		return result, err
	}
	if source == nil {
		return result, errors.New("Plot Select capture requires its SOURCE metadata")
	}
	actor, err := view.Resolve(source.CurrentTree)
	if err != nil {
		return result, err
	}
	if actor != v.actor {
		return result, errors.New("Plot Select capture reached another retained wrapper Actor")
	}
	remaining := 0
	for _, recent := range v.recent {
		if recent != id {
			remaining++
		}
	}
	if v.pageMax > 0 && remaining >= int(v.pageMax) {
		return result, errors.New("Plot Select capture would reach wrapper LRU eviction")
	}
	result.Change, err = source.CaptureActorChange(source.CurrentTree, publication, view, func(actual *nap.CurrentActor) error {
		if actual != v.actor {
			return errors.New("Plot Select capture changed its retained wrapper Actor")
		}
		result.Reached = true
		var callErr error
		result.Selected, callErr = v.SelectSequence(id, registerEvents)
		result.Completed = callErr == nil
		return callErr
	})
	if result.Reached && err != nil {
		v.failure(err)
	}
	return result, err
}
