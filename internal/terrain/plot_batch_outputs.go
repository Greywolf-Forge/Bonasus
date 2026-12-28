// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"

	"bonasusx5/internal/nap"
)

type plotCurrentGroup struct {
	key  plotBatchKey
	rows []plotBatchRow
}

func (b *PlotBatchRows) copyCurrentCategory(category string) (out []plotCurrentGroup, err error) {
	for _, key := range b.categoryKeys(category) {
		rows, err := copyCurrentPlotRows(b.groups[key])
		out = append(out, plotCurrentGroup{key: key, rows: rows})
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

func releaseCurrentPlotCategory(groups []plotCurrentGroup) error {
	for index := range groups {
		if err := releaseCurrentPlotRows(groups[index].rows); err != nil {
			return err
		}
		groups[index].rows = nil
	}
	return nil
}

func appendCurrentPlotOutput(outputs *[]*nap.CurrentAVSlot, ref nap.CurrentAVReference) (err error) {
	if outputs == nil || ref.IsNull() {
		return errors.New("Plot Join output lacks its actual Geometry")
	}
	old := *outputs
	if len(old) >= 0x3fffffff {
		return errors.New("Plot Join pointer vector exceeds the retail domain")
	}
	if len(old) < cap(old) {
		slot := new(nap.CurrentAVSlot)
		if err := slot.Set(ref); err != nil {
			return releasePlotCallers(err, true, slot.Clear)
		}
		*outputs = append(old, slot)
		return nil
	}
	parameter := new(nap.CurrentAVSlot)
	if err := parameter.Set(ref); err != nil {
		return releasePlotCallers(err, true, parameter.Clear)
	}
	defer func() {
		var steps []func() error
		if PlotCleanupPending(err) {
			pending := err
			steps = append(steps, func() error { return finishPlotCleanupCause(pending) })
		}
		steps = append(steps, parameter.Clear)
		err = releasePlotCallers(err, false, steps...)
	}()
	capacity := cap(old) + cap(old)/2
	if capacity > 0x3fffffff {
		capacity = 0
	}
	capacity = max(len(old)+1, capacity)
	next := make([]*nap.CurrentAVSlot, 0, capacity)
	for _, original := range append(old[:len(old):len(old)], parameter) {
		slot := new(nap.CurrentAVSlot)
		next = append(next, slot)
		if err := slot.Set(original.Borrow()); err != nil {
			return releasePlotCallers(err, true, func() error { return releaseCurrentPlotOutputs(next) })
		}
	}

	if err := releaseCurrentPlotOutputs(old); err != nil {
		return releasePlotCallers(err, true, func() error { return releaseCurrentPlotOutputs(next) })
	}
	*outputs = next
	return nil
}

func releaseCurrentPlotOutputs(outputs []*nap.CurrentAVSlot) error {

	for index, slot := range outputs {
		if slot != nil {
			if err := slot.Clear(); err != nil {
				return err
			}
			outputs[index] = nil
		}
	}
	return nil
}
