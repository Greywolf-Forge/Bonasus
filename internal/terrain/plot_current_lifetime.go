// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"

	"bonasusx5/internal/nap"
)

func installPlotEntityBody(field *nap.CurrentAVSlot, ref nap.CurrentAVReference) (err error) {
	parameter := new(nap.CurrentAVSlot)
	defer func() { err = releasePlotCallers(err, false, parameter.Clear) }()
	if err := parameter.Set(ref); err != nil {
		return err
	}
	return field.Set(parameter.Borrow())
}

func (s *PlotCurrentBuilder) initializeRoot(tree *nap.CurrentTree) error {
	if s.body.Host != nil && s.body.Host.Sun != nil {
		if err := tree.SetRootSunLight(s.body.Host.Sun); err != nil {
			return err
		}
	} else if err := tree.SetRootLightScope(nap.CurrentLightsSun); err != nil {
		return err
	}
	local, err := tree.Local(tree.Root())
	if err != nil {
		return err
	}
	local.Translation = s.body.Point
	return tree.SetLocal(tree.Root(), local)
}

func updatePlotRoot(tree *nap.CurrentTree) error {
	if err := tree.PrepareUnitProperties(tree.Root()); err != nil {
		return err
	}
	if err := tree.RefreshLightScopes(tree.Root()); err != nil {
		return err
	}
	return tree.Update(tree.Root(), nap.CurrentUpdate{VisitHidden: true, Controllers: true})
}

func (s *PlotCurrentBuilder) beginMetadata(body *PlotBody, attach *nap.CurrentAttachServices) error {
	parent, err := nap.NewCurrentPlotMetadata(s.tree, body.Point[2], attach)
	if err != nil {
		return err
	}
	ground, err := nap.NewCurrentPlotMetadata(s.ground, body.Point[2], attach)
	if err != nil {
		return err
	}
	s.body, s.parentState, s.groundState = body, parent, ground
	s.imports = make(map[plotCurrentPlacedKey]*nap.CurrentImport)
	s.finished, s.resetReady = false, false
	return nil
}

func (s *PlotCurrentBuilder) BeginRebuild(body *PlotBody, attach *nap.CurrentAttachServices) error {
	if s == nil || body == nil || !s.constructed || !s.resetReady || s.resetting || s.retiring || s.pending != nil {
		return errors.New("Plot rebuild has not completed the physical context reset")
	}
	return s.beginMetadata(body, attach)
}

func (s *PlotCurrentBuilder) KeepCleanup(err error) {
	if s != nil && PlotCleanupPending(err) {
		s.pending = errors.Join(s.pending, err)
	}
}

func (s *PlotCurrentBuilder) finishPending() error {
	if s == nil {
		return nil
	}
	if err := finishPlotCleanupCause(s.pending); err != nil {
		return err
	}
	s.pending = nil
	return nil
}

func (s *PlotCurrentBuilder) Reset(batches *PlotBatchRows) error {
	if s == nil || !s.constructed || s.retiring {
		return errors.New("invalid Plot context reset")
	}
	if err := s.finishPending(); err != nil {
		return err
	}
	if !s.resetting {
		s.resetting, s.resetStep = true, 0
	}
	for s.resetStep < 14 {
		var err error
		switch s.resetStep {
		case 0:
			err = s.ground.ClearNodeChildren(s.groundRoot)
		case 1:
			err = s.tree.ClearNodeChildren(s.buildings)
		case 2:
			err = s.tree.ClearNodeChildren(s.shadow)
		case 3:
			err = s.tree.SetNodeChildGrow(s.shadow, 16)
		case 4:
			err = s.tree.SetNodeChildGrow(s.buildings, 16)
		case 5:
			err = s.ground.PrepareUnitProperties(s.groundRoot)
		case 6:
			err = s.ground.RefreshLightScopes(s.groundRoot)
		case 7:
			err = s.ground.Update(s.groundRoot, nap.CurrentUpdate{VisitHidden: true, Controllers: true})
		case 8:
			err = s.tree.PrepareUnitProperties(s.bodyRoot)
		case 9:
			err = s.tree.RefreshLightScopes(s.bodyRoot)
		case 10:
			err = s.tree.Update(s.bodyRoot, nap.CurrentUpdate{VisitHidden: true, Controllers: true})
		case 11:

			s.bonusSwitch = nap.CurrentAVReference{}
			s.improvementSwitch = nap.CurrentAVReference{}
		case 12:
			if batches != nil {
				err = batches.Reset()
			}
		case 13:

			err = s.destroyPlotAnimations()
		}
		if err != nil {
			s.KeepCleanup(err)
			return err
		}
		s.resetStep++
	}
	s.resetting, s.resetReady, s.finished = false, true, false
	s.parentState, s.groundState, s.imports = nil, nil, nil

	s.tree.ReleaseRetired()
	s.ground.ReleaseRetired()
	return nil
}

func (s *PlotCurrentBuilder) FinishPendingReset(batches *PlotBatchRows) error {
	if s == nil {
		return nil
	}
	if err := s.finishPending(); err != nil {
		return err
	}
	if s.resetting {
		return s.Reset(batches)
	}
	return nil
}

func (s *PlotCurrentBuilder) BeginParentRelease() error {
	if s == nil {
		return nil
	}
	if err := s.finishPending(); err != nil {
		return err
	}
	if s.resetting {
		return errors.New("Plot Parent terminal overtakes an unfinished rebuild")
	}
	s.retiring = true
	if err := s.destroyPlotAnimations(); err != nil {
		return err
	}
	if s.entityLifecycle.Unregister != nil {
		return s.entityLifecycle.Unregister(s, PlotParentEntityBody)
	}
	return nil
}

func (s *PlotCurrentBuilder) ReleaseGround() error {
	if s == nil {
		return nil
	}
	if err := s.finishPending(); err != nil {
		return err
	}
	if s.resetting {
		return errors.New("Plot Ground release overtakes a pending context reset")
	}
	if len(s.animations) != 0 {
		return errors.New("Plot Ground release precedes its Parent wrapper terminal")
	}
	s.retiring = true
	if s.entityLifecycle.Unregister != nil {
		if err := s.entityLifecycle.Unregister(s, PlotGroundEntityBody); err != nil {
			return err
		}
	}
	return s.groundSlot.Clear()
}

func (s *PlotCurrentBuilder) ReleaseParent() error {
	if s == nil {
		return nil
	}
	if err := s.finishPending(); err != nil {
		return err
	}
	if s.resetting || len(s.animations) != 0 || !s.groundSlot.Borrow().IsNull() {
		return errors.New("Plot Parent release precedes Ground/context completion")
	}
	s.retiring = true
	for _, slot := range []*nap.CurrentAVSlot{&s.buildingsSlot, &s.shadowSlot} {
		if err := slot.Clear(); err != nil {
			return err
		}
	}
	if s.entityLifecycle.Unregister != nil {
		if err := s.entityLifecycle.Unregister(s, PlotParentEntityBody); err != nil {
			return err
		}
	}
	return s.bodySlot.Clear()
}

func (s *PlotCurrentBuilder) EntityRoot(part PlotEntityPart) (nap.CurrentAVReference, error) {
	if s == nil {
		return nap.CurrentAVReference{}, errors.New("Plot entity root has no physical builder")
	}
	switch part {
	case PlotParentEntityBody:
		return s.bodySlot.Borrow(), nil
	case PlotGroundEntityBody:
		return s.groundSlot.Borrow(), nil
	default:
		return nap.CurrentAVReference{}, errors.New("unknown Plot entity body")
	}
}
