package formation

import (
	"errors"
	"fmt"
	"slices"

	"bonasusx5/internal/async"
)

type UnitOperation uint8

const (
	UnitCreate UnitOperation = iota
	UnitSetup
	UnitMove
	UnitRemove
	UnitDestroy

	UnitAddMission
	UnitCancelBattle
)

type UnitEvent struct {
	Current            bool
	Op                 UnitOperation
	Serial, Generation uint64
	PreviousGeneration uint64
	Members            int
	Travel             *Travel
	Mission            *UnitMissionObservation
}

type UnitMissionObservation struct {
	MotionSequence uint64
	Owner, Unit    int
	Mission        int
	Definition     *MissionDefinition
}

type UnitPresentationFeed struct{ journal async.Journal[UnitEvent] }

func (f *UnitPresentationFeed) Post(v UnitEvent) {
	if f == nil {
		return
	}
	if v.Travel != nil {
		t := *v.Travel
		t.Serial = v.Serial
		t.From, t.To = slices.Clone(t.From), slices.Clone(t.To)
		if t.Execute != nil {
			x := *t.Execute
			t.Execute = &x
		}
		v.Travel = &t
	}
	if v.Mission != nil {
		m := *v.Mission
		if m.Definition != nil {
			d := m.Definition.Clone()
			m.Definition = &d
		}
		v.Mission = &m
	}
	f.journal.Post(v)
}

func (f *UnitPresentationFeed) Mark() uint64 { return f.journal.Mark() }
func (f *UnitPresentationFeed) TakeThrough(mark uint64) ([]UnitEvent, error) {
	return f.journal.TakeThrough(mark)
}

type unitLifetime struct {
	current    bool
	generation uint64
	members    int
}

func (s *TravelScene) Sync(feed *UnitPresentationFeed, mark uint64, sight map[uint64]Sighting, wrap [2]int, visible func([2]int) bool) error {
	return s.SyncObserved(feed, mark, sight, wrap, visible, nil)
}

func (s *TravelScene) SyncObserved(feed *UnitPresentationFeed, mark uint64, sight map[uint64]Sighting, wrap [2]int, visible func([2]int) bool, observe func(UnitJournalObservation)) error {
	if s.failed != nil {
		return s.failed
	}
	if feed == nil || visible == nil || s.feed != nil && s.feed != feed {
		return errors.New("unit presentation belongs to a different or missing session feed")
	}
	if mark < s.mark {
		return errors.New("unit publication predates the consumed source prefix")
	}
	for _, v := range sight {
		if v.Members < 0 {
			return errors.New("negative physical member visibility count")
		}
	}
	events, err := feed.TakeThrough(mark)
	if err != nil {
		return err
	}
	s.feed = feed
	if uint64(len(events)) != mark-s.mark {
		s.failed = errors.New("unit presentation lost its original constructor/event history")
		return s.failed
	}
	s.prune(sight)
	for _, event := range events {
		at := s.mark + 1
		if err := s.applyUnitEvent(event, at, sight, wrap, visible); err != nil {

			s.failed = fmt.Errorf("unit event %d (%d/%d): %w", at, event.Serial, event.Generation, err)
			return s.failed
		}
		s.mark = at
		if observe != nil {
			observe(observeUnitJournalEvent(at, event))
		}
	}
	for id, v := range sight {
		body, ok := s.live[id]
		if !ok || body.current || v.Generation == 0 || body.generation != v.Generation || v.Members < 0 || v.Members > body.members {
			s.failed = fmt.Errorf("unit sight %d/%d does not name its current physical body", id, v.Generation)
			return s.failed
		}
	}
	return nil
}

func (s *TravelScene) applyUnitEvent(e UnitEvent, at uint64, sight map[uint64]Sighting, wrap [2]int, visible func([2]int) bool) error {
	if e.Serial == 0 {
		return errors.New("zero unit entity serial")
	}
	body, exists := s.live[e.Serial]
	if e.Op == UnitCreate {
		if exists || e.Serial <= s.lastSerial || e.Generation != 0 {
			return errors.New("duplicate or reused unit entity lifetime")
		}
		if s.live == nil {
			s.live = make(map[uint64]unitLifetime)
		}
		s.live[e.Serial] = unitLifetime{}
		s.lastSerial = e.Serial
		return nil
	}
	if !exists {
		return errors.New("event for a retired or unobserved unit")
	}
	switch e.Op {
	case UnitAddMission, UnitCancelBattle:
		if e.Mission == nil || e.Mission.MotionSequence == 0 {
			return errors.New("unit mission observation lacks its completed source record")
		}
		if e.Generation != body.generation || e.Current != body.current {
			return errors.New("unit mission observation names a stale body or changed execution owner")
		}
		if e.Op == UnitAddMission {
			d := e.Mission.Definition
			if d == nil || d.Mission != e.Mission.Mission || d.Participants[0].Entity != e.Serial {
				return errors.New("AddMission observation lost its detached definition or source attacker")
			}
		} else if e.Mission.Definition != nil {
			return errors.New("CancelBattle observation invents a mission definition")
		}

		return nil
	case UnitSetup:
		if e.Generation == 0 || e.Generation <= s.lastBody || e.PreviousGeneration != body.generation || e.Members < 0 {
			return errors.New("setup does not replace the reached physical body")
		}
		s.live[e.Serial] = unitLifetime{generation: e.Generation, members: e.Members, current: e.Current}
		s.lastBody = e.Generation
		delete(s.units, e.Serial)
	case UnitRemove:
		if e.Generation == 0 || e.Generation != body.generation || e.Current != body.current {
			return errors.New("remove names a stale physical body or changed execution owner")
		}

		if !body.current {
			s.live[e.Serial] = unitLifetime{}
		}
		delete(s.units, e.Serial)
	case UnitDestroy:
		if body.current {
			if !e.Current || e.Generation == 0 || e.Generation != body.generation {
				return errors.New("CURRENT destroy names another physical body or execution owner")
			}
		} else if e.Current || e.Generation != 0 || body.generation != 0 {
			return errors.New("entity destroyed before its body retirement")
		}
		delete(s.live, e.Serial)
		delete(s.units, e.Serial)
	case UnitMove:
		if e.Generation == 0 || e.Generation != body.generation || e.Current != body.current {
			return errors.New("movement names a stale body or changed execution owner")
		}
		if e.Current {

			delete(s.units, e.Serial)
			return nil
		}
		if e.Travel == nil {
			return errors.New("legacy movement lacks its actual travel payload")
		}
		if e.Travel.Execute == nil && (len(e.Travel.From) != len(e.Travel.To) || len(e.Travel.To) > body.members) {
			return errors.New("inconsistent physical movement member counts")
		}
		v, ok := sight[e.Serial]
		if !ok || v.Generation != e.Generation || at <= v.After {
			return nil
		}
		return s.travel(sight, at, []Travel{*e.Travel}, wrap, visible)
	default:
		return errors.New("unknown unit presentation operation")
	}
	return nil
}

func (s *TravelScene) CheckCurrentBody(serial, generation uint64, members int) error {
	if s.failed != nil {
		return s.failed
	}
	body, present := s.live[serial]
	if !present || !body.current || generation == 0 || body.generation != generation || members < 0 || body.members != members {
		return fmt.Errorf("CURRENT publication %d/%d does not name its consumed physical body", serial, generation)
	}
	return nil
}
