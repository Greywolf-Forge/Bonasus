// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

func (s *PlotMetadata) AppendCurrentActor(actor *CurrentActor) error {
	if !s.validMetadataTree() || s.phase != 0 {
		return errors.New("Plot Actor schedule requires its construction phase")
	}
	view, err := s.ActorView(actor)
	if err != nil {
		return err
	}
	s.actorSchedule = append(s.actorSchedule, view)
	return nil
}

func (s *PlotMetadata) AdvanceCurrentActors(tree *CurrentTree, seconds float32, receive func(*CurrentActor, CurrentAnimationEvent) error) error {
	if s == nil || s.CurrentTree == nil || tree == nil ||
		s.phase != plotContoursDone && s.phase != plotActorDone ||
		tree.root != s.root || len(tree.nodes) != len(s.nodes) {
		return errors.New("Plot Actor advance requires its completed contours and CURRENT tree")
	}
	for _, view := range s.actorSchedule {
		actor, err := view.Resolve(tree)
		if err != nil {
			return fmt.Errorf("Plot Actor schedule: %w", err)
		}
		if err := actor.AdvanceWithReceiver(float64(seconds), func(event CurrentAnimationEvent) error {
			if receive == nil {
				return unsupportedCurrent("Plot Actor callback lacks its actual receiver")
			}
			return receive(actor, event)
		}); err != nil {
			return err
		}
	}
	return nil
}
