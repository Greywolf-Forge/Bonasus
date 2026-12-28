// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"
	"sort"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

func (b *PlotBatchRows) AddCurrent(acquired *nap.AcquiredPlotSource, model *nap.PlotModel, piece *nap.PlotPiece, group, source string, frame lsystem.DefinitionTransform, precision lsystem.DefinitionPrecision, heights nap.PlotNodeHeights) (err error) {
	if b == nil || acquired == nil || acquired.Origin == nil || piece == nil || model == nil {
		return errors.New("physical Plot row lacks its actual acquired geometry")
	}
	if b.pending != nil {
		return b.pending
	}
	if b.releaseMode != 0 || b.released || !b.current && len(b.groups) != 0 {
		return errors.New("physical Plot row cannot enter an immutable or retiring context")
	}
	switch piece.Attachment {
	case nap.PlotShadow, nap.PlotGround, nap.PlotBuildings:
	default:
		return errors.New("physical Plot row has an unknown category")
	}
	if precision != lsystem.DefinitionPrecision24 {
		return errors.New("plot batch requires PC24 scene arithmetic")
	}
	if _, err := acquired.RootReference(); err != nil {
		return err
	}
	object, err := acquired.Origin.RecordObject(piece.Object)
	if err != nil {
		return err
	}
	ref, err := acquired.Origin.Tree().AVReference(object)
	if err != nil {
		return err
	}
	shape, transform, err := model.BatchSource(piece, frame, precision, heights)
	if err != nil {
		return err
	}
	if _, err := acquired.Origin.Tree().GeometryData(object); err != nil {
		return err
	}
	b.current = true
	if b.groups == nil {
		b.groups = make(map[plotBatchKey][]plotBatchRow)
	}

	local := new(nap.CurrentAVSlot)
	if err := local.Set(ref); err != nil {
		b.pending = releasePlotCallers(err, true, local.Clear)
		return b.pending
	}
	defer func() {
		var steps []func() error
		if PlotCleanupPending(err) {
			pending := err
			steps = append(steps, func() error { return finishPlotCleanupCause(pending) })
		}
		steps = append(steps, local.Clear)
		err = releasePlotCallers(err, false, steps...)
		if err != nil {
			b.pending = err
		}
	}()
	key := plotBatchKey{piece.Attachment, group}
	row := plotBatchRow{shape: shape, frame: transform, source: source, geometry: local}
	return b.appendCurrentRow(key, row)
}

func (b *PlotBatchRows) appendCurrentRow(key plotBatchKey, row plotBatchRow) (err error) {
	rows := b.groups[key]
	if len(rows) < cap(rows) {
		copy := row
		copy.geometry = new(nap.CurrentAVSlot)
		if err := copy.geometry.Set(row.geometry.Borrow()); err != nil {
			return releasePlotCallers(err, true, copy.geometry.Clear)
		}
		b.groups[key] = append(rows, copy)
		return nil
	}
	parameter := new(nap.CurrentAVSlot)
	if err := parameter.Set(row.geometry.Borrow()); err != nil {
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
	capacity := max(len(rows)+1, cap(rows)+cap(rows)/2)
	next := make([]plotBatchRow, 0, capacity)
	for _, original := range append(rows[:len(rows):len(rows)], row) {
		copy := original
		copy.geometry = new(nap.CurrentAVSlot)
		next = append(next, copy)
		if err := copy.geometry.Set(original.geometry.Borrow()); err != nil {
			return releasePlotCallers(err, true, func() error { return releaseCurrentPlotRows(next) })
		}
	}
	if err := releaseCurrentPlotRows(rows); err != nil {
		return releasePlotCallers(err, true, func() error { return releaseCurrentPlotRows(next) })
	}
	b.groups[key] = next
	return nil
}

func copyCurrentPlotRows(rows []plotBatchRow) (out []plotBatchRow, err error) {

	out = make([]plotBatchRow, 0, len(rows))
	for _, row := range rows {
		if row.geometry == nil {
			return out, errors.New("CURRENT category copy has an unowned geometry row")
		}
		copy := row
		copy.geometry = new(nap.CurrentAVSlot)
		out = append(out, copy)
		if err := copy.geometry.Set(row.geometry.Borrow()); err != nil {
			return out, err
		}
	}
	return out, nil
}

func releaseCurrentPlotRows(rows []plotBatchRow) error {

	for index := range rows {
		if slot := rows[index].geometry; slot != nil {
			if err := slot.Clear(); err != nil {
				return err
			}
			rows[index].geometry = nil
		}
	}
	return nil
}

func (b *PlotBatchRows) categoryKeys(category string) []plotBatchKey {
	var keys []plotBatchKey
	for key := range b.groups {
		if key.attachment == category {
			keys = append(keys, key)
		}
	}
	count := max(1, (len(keys)+3)/4)
	sort.Slice(keys, func(i, j int) bool {
		a, c := plotGroupBucket(keys[i].group, count), plotGroupBucket(keys[j].group, count)
		if a != c {
			return a < c
		}
		return keys[i].group < keys[j].group
	})
	return keys
}

func (b *PlotBatchRows) Reset() error {
	if err := b.releaseCurrent(1); err != nil {
		return releasePlotCallers(err, true, func() error { return b.releaseCurrent(1) })
	}
	return nil
}

func (b *PlotBatchRows) Release() error {
	if err := b.releaseCurrent(2); err != nil {
		return releasePlotCallers(err, true, func() error { return b.releaseCurrent(2) })
	}
	return nil
}

func (b *PlotBatchRows) releaseCurrent(mode uint8) error {
	if b == nil || b.released {
		return nil
	}
	if b.pending != nil {
		if err := finishPlotCleanupCause(b.pending); err != nil {
			return err
		}
		b.pending = nil
	}
	if b.releaseMode == 1 && mode == 2 {

		if err := b.releaseCurrent(1); err != nil {
			return err
		}
	}
	if b.releaseMode != 0 && b.releaseMode != mode {
		return errors.New("Plot context has another pending retirement operation")
	}
	if b.releaseMode == 0 {
		b.releaseMode = mode
		categories := []string{nap.PlotShadow, nap.PlotGround, nap.PlotBuildings}
		if mode == 2 {
			categories[0], categories[2] = categories[2], categories[0]
		}
		for _, category := range categories {
			b.releaseKeys = append(b.releaseKeys, b.categoryKeys(category)...)
		}
	}
	for len(b.releaseKeys) != 0 {
		key := b.releaseKeys[0]
		if err := releaseCurrentPlotRows(b.groups[key]); err != nil {
			return err
		}
		delete(b.groups, key)
		b.releaseKeys = b.releaseKeys[1:]
	}
	b.groups, b.releaseKeys = nil, nil
	b.current, b.released = false, mode == 2
	b.releaseMode = 0
	return nil
}
