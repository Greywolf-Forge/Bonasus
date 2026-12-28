// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type PlotDepartureCapture struct {
	Changes    []*nap.CurrentActorGraphChange
	Delay      float32
	Index      int
	Call       presentation.CurrentPlotSequenceChangeResult
	TimingRead bool
}

func (b *PlotCurrentBuilder) CaptureDeparture(publication *PlotCurrent, delay float32) (out PlotDepartureCapture, err error) {
	out.Delay, out.Index = delay, -1
	if b == nil || b.tree == nil || !b.constructed || b.resetting || b.retiring || b.pending != nil ||
		b.parentState == nil || b.parentState.CurrentTree != b.tree || publication == nil || publication.Parent == nil {
		return out, errors.New("Plot departure lacks its live physical builder and publication")
	}

	for index := 0; index < len(b.animations); index++ {
		out.Index, out.Call, out.TimingRead = index, presentation.CurrentPlotSequenceChangeResult{}, false
		wrapper := b.animations[index]
		if wrapper == nil || wrapper.Actor() == nil {
			return out, errors.New("Plot departure reached a NULL animation wrapper or Actor")
		}

		_, found, err := wrapper.Actor().BorrowKFM().Action(4)
		if err != nil {
			return out, err
		}
		if !found {
			continue
		}
		view, err := b.parentState.ActorView(wrapper.Actor())
		if err != nil {
			return out, err
		}
		out.Call, err = wrapper.CapturePlotSequenceChangeResult(b.parentState, publication.Parent, view, 4, wrapper.RegisterText())
		if out.Call.Change != nil {
			out.Changes = append(out.Changes, out.Call.Change)
		}
		if err != nil {
			return out, err
		}

		if index >= len(b.animations) || b.animations[index] == nil || b.animations[index].Actor() == nil {
			return out, errors.New("Plot departure lost its wrapper after completed Select")
		}
		sequence, found, err := b.animations[index].Actor().LoadedSequence(4)
		if err != nil {
			return out, err
		}
		if !found || sequence.IsNull() {
			continue
		}
		timing, err := sequence.Timing()
		if err != nil {
			return out, err
		}
		out.Delay = plotSequenceDelay(timing)
		out.TimingRead = true
	}
	return out, nil
}

func plotSequenceDelay(timing nap.CurrentSequenceTiming) float32 {
	return float32(pc24.Div(pc24.Sub(float64(timing.Stop), float64(timing.Start)), float64(timing.Frequency)))
}
