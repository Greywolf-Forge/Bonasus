// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
)

type ShipActor struct {
	assets     *nap.CurrentAssets
	tool       *nap.CurrentKFMSource
	model      *nap.CurrentAsset
	actor      *nap.CurrentActor
	loading    *nap.CurrentKFSource
	projection *nap.SpaceShipProjection
	preview    int32
}

func NewShipActor(assets *nap.CurrentAssets, file, cameraNode string) (*ShipActor, error) {
	if assets == nil || file == "" {
		return nil, errors.New("spaceship requires the active graphics owner and model")
	}
	s := &ShipActor{assets: assets, preview: -1}
	if err := s.open(file, cameraNode); err != nil {
		return s, fmt.Errorf("open spaceship %q: %w", file, err)
	}
	return s, nil
}

func (s *ShipActor) open(file, cameraNode string) error {
	var err error
	s.tool, err = s.assets.AcquireKFM(file, 8)
	if err != nil {
		return err
	}
	if s.tool == nil {
		return errors.New("missing spaceship KFM")
	}
	dir, err := nap.CurrentActorSourceDirectory(file)
	if err != nil {
		return err
	}
	tool := s.tool.BorrowKFM()
	var empty *nap.CurrentImport
	s.actor, _, err = empty.BindCurrentKFMReference(tool, dir)
	if err != nil {
		return err
	}
	if err = s.tool.ReleaseRoot(); err != nil {
		return err
	}
	s.tool = nil
	base, _, err := tool.BasePath()
	if err != nil {
		return err
	}
	model, _, err := tool.ModelName()
	if err != nil {
		return err
	}
	s.model, err = s.assets.Acquire(base+model, 0x24)
	if err != nil {
		return err
	}
	if s.model == nil || s.model.Origin == nil {
		return errors.New("missing spaceship NIF")
	}
	origin := s.model.Origin
	root := origin.Root()
	accepted, err := s.actor.RebindBody(origin, root)
	if err != nil {
		return err
	}
	if !accepted {
		return errors.New("spaceship actor rejected its body")
	}
	tree := origin.Tree()
	if err = tree.PrepareUnitProperties(root); err != nil {
		return err
	}
	if err = tree.RefreshLightScopes(root); err != nil {
		return err
	}
	if err = tree.UpdateAndParents(root, nap.CurrentUpdate{Controllers: true, VisitHidden: true}); err != nil {
		return err
	}
	s.projection, err = s.model.ShipProjection(cameraNode)
	return err
}

func (s *ShipActor) load(event int32) error {
	if event < 0 || uint16(event) == nap.CurrentNoSequence {
		return fmt.Errorf("invalid ship event %d", event)
	}
	seq, ok, err := s.actor.LoadedSequence(uint16(event))
	if err != nil {
		return err
	}
	if ok && !seq.IsNull() {
		return nil
	}
	file, ok, err := s.actor.BorrowKFM().CurrentKFResource32(uint32(event))
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("missing spaceship action %d", event)
	}
	s.loading, err = s.assets.AcquireKF(file, 0x22)
	if err != nil {
		return err
	}
	if s.loading == nil {
		return fmt.Errorf("missing spaceship sequence %q", file)
	}
	accepted, err := s.actor.LoadCurrentSequence(uint16(event), s.loading)
	if err != nil {
		return fmt.Errorf("bind spaceship sequence %q: %w", file, err)
	}
	if err = s.loading.ReleaseRoot(); err != nil {
		return err
	}
	s.loading = nil
	if !accepted {
		return fmt.Errorf("spaceship rejected sequence %q", file)
	}
	return nil
}

func (s *ShipActor) Camera(event int32) error {
	if err := s.load(event); err != nil {
		return err
	}
	return s.actor.RequestSequence(uint16(event))
}

func (s *ShipActor) Activate(event, priority int32) error {
	if priority < math.MinInt8 || priority > math.MaxInt8 {
		return fmt.Errorf("invalid spaceship priority %d", priority)
	}
	if err := s.load(event); err != nil {
		return err
	}

	_, err := s.actor.ActivateAdditionalSequence(uint16(event), nap.CurrentActivation{Priority: int8(priority), Weight: 1})
	return err
}

func (s *ShipActor) Preview(event, part int32) error {
	if s.preview == event {
		return nil
	}
	if s.preview >= 0 {
		if _, err := s.actor.StopAdditionalSequence(uint16(s.preview), 0); err != nil {
			return err
		}
	}
	s.preview = event
	if event < 0 {
		return nil
	}
	return s.Activate(event, part+2)
}

func (s *ShipActor) Advance(elapsed, delta, speed float32) error {
	if err := s.actor.Advance(float64(elapsed), nil); err != nil {
		return err
	}
	if err := s.actor.Publish(float64(elapsed)); err != nil {
		return err
	}
	i := s.model.Origin
	if err := i.Tree().UpdateAndParents(i.Root(), nap.CurrentUpdate{Time: elapsed, Controllers: true, VisitHidden: true}); err != nil {
		return err
	}
	return s.projection.MoveCamera(delta, speed)
}

func (s *ShipActor) Snapshot() (*nap.SpaceShipPose, error) {
	return s.projection.Snapshot()
}

func (s *ShipActor) Close() error {
	if s.actor != nil {
		if err := s.actor.Destroy(); err != nil {
			return err
		}
		s.actor = nil
	}
	if s.loading != nil {
		if err := s.loading.ReleaseRoot(); err != nil {
			return err
		}
		s.loading = nil
	}
	if s.model != nil {
		if err := s.model.ReleaseRoot(); err != nil {
			return err
		}
		s.model = nil
		s.projection = nil
	}
	if s.tool != nil {
		if err := s.tool.ReleaseRoot(); err != nil {
			return err
		}
		s.tool = nil
	}
	return nil
}
