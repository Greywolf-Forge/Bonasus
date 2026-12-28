// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (s *PlotCurrentBuilder) finishCurrentBatches(b *PlotBatchRows, joined []*PlotBatch) (err error) {
	if b == nil || b.releaseMode != 0 || b.released || len(joined) != 0 && !b.current {
		return errors.New("Plot Join lacks its live physical row context")
	}
	if b.pending != nil {
		return b.pending
	}
	defer func() {
		if err != nil {
			b.pending = err
		}
	}()
	next := 0
	for _, category := range []string{nap.PlotShadow, nap.PlotGround, nap.PlotBuildings} {
		groups, err := b.copyCurrentCategory(category)
		if err != nil {
			return releasePlotCallers(err, false, func() error { return releaseCurrentPlotCategory(groups) })
		}
		if err := s.finishCurrentCategory(groups, joined, &next); err != nil {
			return err
		}
	}
	if next != len(joined) {
		return errors.New("Plot Join has an output without its actual category/prototype")
	}
	return nil
}

func (s *PlotCurrentBuilder) finishCurrentCategory(groups []plotCurrentGroup, joined []*PlotBatch, next *int) (err error) {
	defer func() {
		var steps []func() error
		if PlotCleanupPending(err) {
			pending := err
			steps = append(steps, func() error { return finishPlotCleanupCause(pending) })
		}
		steps = append(steps, func() error { return releaseCurrentPlotCategory(groups) })
		err = releasePlotCallers(err, false, steps...)
	}()
	for index := range groups {
		group := &groups[index]
		if len(group.rows) == 0 {
			continue
		}
		start, inputs := *next, 0
		for *next < len(joined) {
			batch := joined[*next]
			if batch == nil || batch.Attachment != group.key.attachment || batch.Group != group.key.group {
				break
			}
			inputs += batch.Inputs
			*next = *next + 1
		}
		if start == *next || inputs != len(group.rows) {
			return errors.New("Plot Join partitions differ from their physical row group")
		}
		if err := s.finishCurrentGroup(group, joined[start:*next]); err != nil {
			return err
		}
	}
	return nil
}

func (s *PlotCurrentBuilder) finishCurrentGroup(group *plotCurrentGroup, joined []*PlotBatch) (err error) {
	owner, dst := s.tree, s.buildings
	switch group.key.attachment {
	case nap.PlotShadow:
		dst = s.shadow
	case nap.PlotGround:
		owner, dst = s.ground, s.groundRoot
	case nap.PlotBuildings:
	default:
		return errors.New("unknown physical Plot category")
	}
	prototype := new(nap.CurrentAVSlot)
	var outputs []*nap.CurrentAVSlot
	defer func() {
		var steps []func() error
		if PlotCleanupPending(err) {
			pending := err
			steps = append(steps, func() error { return finishPlotCleanupCause(pending) })
		}

		steps = append(steps, func() error { return releaseCurrentPlotOutputs(outputs) }, prototype.Clear,
			func() error {
				if err := releaseCurrentPlotRows(group.rows); err != nil {
					return err
				}
				group.rows = nil
				return nil
			})
		err = releasePlotCallers(err, false, steps...)
	}()
	if len(group.rows) == 0 || group.rows[0].geometry == nil {
		return errors.New("Plot Join has no physical first-row prototype")
	}
	if err := prototype.Set(group.rows[0].geometry.Borrow()); err != nil {
		return err
	}
	for _, batch := range joined {
		if err := appendCurrentJoinedShape(owner, prototype.Borrow(), batch, &outputs); err != nil {
			return err
		}
	}

	for _, output := range outputs {
		ref := output.Borrow()
		tree, root, err := ref.Resolve()
		if err != nil {
			return err
		}
		if tree != owner {
			return errors.New("Plot Join output changed its actual constructor namespace")
		}
		if err := owner.Attach(dst, root, false); err != nil {
			return err
		}
		if group.key.attachment != nap.PlotBuildings {

			if err := ref.UpdateSelected(0, false); err != nil {
				return err
			}
		}
	}
	return nil
}

func appendCurrentJoinedShape(owner *nap.CurrentTree, prototype nap.CurrentAVReference, batch *PlotBatch, outputs *[]*nap.CurrentAVSlot) (err error) {

	data := batch.CurrentShape().Data
	root, err := owner.NewGeometry(nap.RestShape{Coordinates: nap.ShapeModelLocal, Data: data})
	if err != nil {
		return err
	}
	ref, err := owner.AVReference(root)
	if err != nil {
		return err
	}
	local := new(nap.CurrentAVSlot)
	defer func() {
		var steps []func() error
		if PlotCleanupPending(err) {
			pending := err
			steps = append(steps, func() error { return finishPlotCleanupCause(pending) })
		}
		steps = append(steps, local.Clear)
		err = releasePlotCallers(err, false, steps...)
	}()
	if err := local.Set(ref); err != nil {
		return err
	}

	if err := owner.CopyOnlyProperties(root, prototype); err != nil {
		return err
	}
	if err := owner.PrepareUnitProperties(root); err != nil {
		return err
	}
	if err := owner.UpdateAndParents(root, nap.CurrentUpdate{VisitHidden: true, Controllers: true}); err != nil {
		return err
	}
	return appendCurrentPlotOutput(outputs, local.Borrow())
}
