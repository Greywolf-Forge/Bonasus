// SPDX-License-Identifier: MIT
package nap

import "math"

type CurrentActorSlot struct {
	actor                     *CurrentActor
	pendingNext               *CurrentActor
	pendingRelease            bool
	pendingRetain             bool
	memberStarted, memberDone bool
}

func (s *CurrentActorSlot) Borrow() *CurrentActor {
	if s == nil {
		return nil
	}
	return s.actor
}

func (a *CurrentActor) ReferenceCount() (uint32, error) {
	if a == nil || !a.physicalActor {
		return 0, unsupportedCurrent("CURRENT Actor has no physical reference header")
	}
	return a.strongReferences, nil
}

func retainCurrentActor(a *CurrentActor) error {
	if a == nil {
		return nil
	}
	if !a.physicalActor || a.physicalCtorPhase != 3 || a.terminal || a.retired ||
		a.lastRelease || a.allocationRetired || a.strongReferences == math.MaxUint32 {
		return unsupportedCurrent("CURRENT Actor retain requires its live completed allocation")
	}
	a.strongReferences++
	return nil
}

func releaseCurrentActor(a *CurrentActor) error {
	if a == nil {
		return nil
	}
	if !a.physicalActor {
		return unsupportedCurrent("CURRENT Actor release lacks its physical reference header")
	}
	if a.allocationRetired {
		return nil
	}
	if !a.lastRelease {
		if a.strongReferences == 0 {
			return unsupportedCurrent("CURRENT Actor has no releasable strong reference")
		}
		a.strongReferences--
		if a.strongReferences != 0 {
			return nil
		}
		a.lastRelease = true
	}
	if err := a.Destroy(); err != nil {
		return err
	}

	a.allocationRetired = true
	return nil
}

func (s *CurrentActorSlot) Set(next *CurrentActor) error {
	if s == nil {
		return unsupportedCurrent("nil CURRENT Actor owner slot")
	}
	if s.memberStarted {
		return unsupportedCurrent("CURRENT Actor member slot is retiring")
	}
	if s.pendingRetain {
		if err := retainCurrentActor(s.actor); err != nil {
			return err
		}
		s.pendingRetain = false
	}
	if s.pendingRelease {
		if s.pendingNext != next {
			return unsupportedCurrent("CURRENT Actor assignment must finish its captured next pointer")
		}
	} else {
		if s.actor == next {
			if next != nil && (next.lastRelease || next.terminal || next.retired || next.allocationRetired) {
				return unsupportedCurrent("CURRENT Actor slot is pending terminal release")
			}
			return nil
		}
		if next != nil && (!next.physicalActor || next.allocationRetired) {
			return unsupportedCurrent("CURRENT Actor assignment requires a physical allocation")
		}
		if s.actor != nil {
			s.pendingRelease, s.pendingNext = true, next
		}
	}
	if s.actor != nil {
		if err := releaseCurrentActor(s.actor); err != nil {
			return err
		}
	}
	s.actor = next
	s.pendingRelease, s.pendingNext = false, nil
	if next != nil {
		s.pendingRetain = true
		if err := retainCurrentActor(next); err != nil {
			return err
		}
		s.pendingRetain = false
	}
	return nil
}

func (s *CurrentActorSlot) Clear() error { return s.Set(nil) }

func (s *CurrentActorSlot) ReleaseMember() error {
	if s == nil {
		return unsupportedCurrent("nil CURRENT Actor member slot")
	}
	if s.memberDone {
		return nil
	}
	if s.pendingRelease || s.pendingRetain {
		return unsupportedCurrent("CURRENT Actor member terminal cannot unwind an unfinished assignment")
	}
	s.memberStarted = true
	if err := releaseCurrentActor(s.actor); err != nil {
		return err
	}
	s.memberDone = true
	return nil
}
