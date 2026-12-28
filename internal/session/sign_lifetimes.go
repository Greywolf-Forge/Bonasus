//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/presentation"
)

func (h *services) captureSignLifetimes(publication *presentation.UnitFramePublication) error {
	if publication == nil {
		return errors.New("Sign census lacks its frame publication")
	}
	complete := publication.OrdinaryEffects.Complete
	publication.OrdinaryEffects.Complete = false
	if h == nil || publication.Frame.Incarnation != h.render.epoch {
		return errors.New("Sign census belongs to a different WORLD incarnation")
	}
	s := &h.signs
	seen := make(map[presentation.GeneratedModelRootIdentity]bool)
	for _, id := range publication.OrdinaryEffects.GeneratedRoots {
		if err := id.Validate(); err != nil {
			return err
		}
		if seen[id] {
			return errors.New("generated census repeats a physical root identity")
		}
		seen[id] = true
	}
	records := make(map[MapSignRef]bool)
	appendRecord := func(r *mapSignRecord) error {
		if s.world.Session == 0 || s.world.Generation == 0 || r.ref.Session != s.world.Session ||
			r.ref.Generation != s.world.Generation || r.ref.Serial == 0 || records[r.ref] {
			return errors.New("Sign census reached a foreign or repeated record owner")
		}
		records[r.ref] = true
		root, err := r.physical.model.borrowRoot()
		if err != nil {
			return err
		}
		if root < 0 {
			return nil
		}
		if r.physical.retired || r.query.host != h || r.query.world != r.ref || r.query.owner != r.value.Owner {
			return errors.New("Sign census lost its actual physical record/host binding")
		}
		id := presentation.GeneratedModelRootIdentity{
			Namespace: presentation.GeneratedModelMapSign,
			Session:   r.ref.Session, Generation: r.ref.Generation, Serial: r.ref.Serial, Root: root,
		}
		if err := id.Validate(); err != nil {
			return err
		}
		if seen[id] {
			return errors.New("Sign census repeats a generated model root")
		}
		seen[id] = true
		publication.OrdinaryEffects.GeneratedRoots = append(publication.OrdinaryEffects.GeneratedRoots, id)
		return nil
	}
	liveSuffix := false
	for _, r := range s.records {
		if r == nil {
			if !s.clearing || liveSuffix {
				return errors.New("Sign census reached NULL outside the consumed clear prefix")
			}
			continue
		}
		liveSuffix = true
		if err := appendRecord(r); err != nil {
			return err
		}
	}
	if s.pendingDestructor != nil {
		if err := appendRecord(s.pendingDestructor); err != nil {
			return err
		}
	}
	publication.OrdinaryEffects.Complete = complete
	return nil
}
