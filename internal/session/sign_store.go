//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"
	"math"
	"slices"
)

type MapSignRef struct {
	Session            uintptr
	Generation, Serial uint64
}

type MapSignValue struct {
	X, Y, Owner int32
	Caption     []uint16
}

type mapSignRecord struct {
	ref      MapSignRef
	value    MapSignValue
	physical signEntity
	query    signGraphQueries
}

type mapSignState struct {
	world                          MapSignRef
	issuedGeneration, issuedRecord uint64
	records                        []*mapSignRecord
	pendingDestructor              *mapSignRecord
	clearing                       bool
}

func (s *mapSignState) requireIdle() error {
	if s.clearing || s.pendingDestructor != nil {
		return errors.New("Sign manager has an unfinished physical terminal")
	}
	return nil
}

func (s *mapSignState) begin(session uintptr) error {
	if err := s.requireIdle(); err != nil {
		return err
	}
	if session == 0 || s.world.Generation != 0 || len(s.records) != 0 || s.issuedGeneration == math.MaxUint64 {
		return errors.New("Sign map owner is active, absent or exhausted")
	}
	s.issuedGeneration++
	s.world = MapSignRef{Session: session, Generation: s.issuedGeneration}
	return nil
}

func (s *mapSignState) requireWorld(ref MapSignRef) error {
	if err := s.requireIdle(); err != nil {
		return err
	}
	if s.world.Session == 0 || s.world.Generation == 0 || ref.Session != s.world.Session || ref.Generation != s.world.Generation {
		return errors.New("Sign belongs to a retired or foreign map")
	}
	return nil
}

func committedSign(value MapSignValue) MapSignValue {
	text := value.Caption
	if n := slices.Index(text, 0); n >= 0 {
		text = text[:n]
	}
	value.Caption = slices.Clone(text)
	return value
}

func (s *mapSignState) find(x, y, owner int32) (int, error) {
	if err := s.requireIdle(); err != nil {
		return -1, err
	}
	for i, r := range s.records {
		if r == nil {
			return -1, errors.New("Sign lookup reached a NULL manager slot")
		}
		if r.value.X == x && r.value.Y == y && r.value.Owner == owner {
			return i, nil
		}
	}
	return -1, nil
}

func (s *mapSignState) ordinaryAdd(world MapSignRef, value MapSignValue, construct func(*mapSignRecord) error) (MapSignRef, bool, error) {
	if err := s.requireWorld(world); err != nil {
		return MapSignRef{}, false, err
	}
	at, err := s.find(value.X, value.Y, value.Owner)
	if err != nil {
		return MapSignRef{}, false, err
	}
	if at >= 0 {
		return s.records[at].ref, false, nil
	}
	if s.issuedRecord == math.MaxUint64 || len(s.records) >= math.MaxInt32 {
		return MapSignRef{}, false, errors.New("Sign record identity or signed count exhausted")
	}
	if construct == nil {
		return MapSignRef{}, false, errors.New("ordinary Sign has no actual constructor")
	}
	s.issuedRecord++
	ref := s.world
	ref.Serial = s.issuedRecord
	r := newMapSignRecord(ref, value)
	if err = construct(r); err != nil {
		r.physical.failed(err)
		s.pendingDestructor = r
		return MapSignRef{}, false, err
	}
	s.records = append(s.records, r)
	return r.ref, true, nil
}

func (s *mapSignState) remove(world MapSignRef, x, y, owner int32) (bool, error) {
	if err := s.requireWorld(world); err != nil {
		return false, err
	}
	at, err := s.find(x, y, owner)
	if err != nil {
		return false, err
	}
	if at < 0 {
		return false, nil
	}
	s.pendingDestructor = s.records[at]
	s.records = slices.Delete(s.records, at, at+1)
	if err := s.pendingDestructor.retireWithCallerLocals(); err != nil {
		return true, err
	}
	s.pendingDestructor = nil
	return true, nil
}

func (s *mapSignState) at(index int) (MapSignRef, error) {
	if err := s.requireIdle(); err != nil {
		return MapSignRef{}, err
	}

	if index < 0 || index >= len(s.records) {
		return MapSignRef{}, errors.New("Sign index is outside the committed manager")
	}
	if s.records[index] == nil {
		return MapSignRef{}, errors.New("Sign index reached a NULL manager slot")
	}
	return s.records[index].ref, nil
}

func (s *mapSignState) read(ref MapSignRef) (MapSignValue, error) {
	if err := s.requireWorld(ref); err != nil {
		return MapSignValue{}, err
	}
	for _, r := range s.records {
		if r == nil {
			return MapSignValue{}, errors.New("Sign read reached a NULL manager slot")
		}
		if r.ref.Serial == ref.Serial {
			out := r.value
			out.Caption = slices.Clone(out.Caption)
			return out, nil
		}
	}
	return MapSignValue{}, errors.New("Sign record has retired")
}

func (s *mapSignState) restore(world MapSignRef, values []MapSignValue) error {
	if err := s.requireWorld(world); err != nil {
		return err
	}
	if len(s.records) != 0 {
		return errors.New("Sign restore requires an empty committed manager")
	}
	if len(values) > math.MaxInt32 || uint64(len(values)) > math.MaxUint64-s.issuedRecord {
		return errors.New("loaded Sign count or identities exceed representation")
	}
	rows := make([]*mapSignRecord, len(values))
	for i, value := range values {
		ref := s.world
		ref.Serial = s.issuedRecord + uint64(i) + 1
		rows[i] = newMapSignRecord(ref, committedSign(value))
	}
	s.records = rows
	s.issuedRecord += uint64(len(rows))
	return nil
}

func (s *mapSignState) snapshot() ([]MapSignValue, error) {
	if err := s.requireIdle(); err != nil {
		return nil, err
	}
	out := make([]MapSignValue, len(s.records))
	for i, r := range s.records {
		if r == nil {
			return nil, errors.New("Sign save reached a NULL manager slot")
		}
		out[i] = r.value
		out[i].Caption = slices.Clone(r.value.Caption)
	}
	return out, nil
}

func (s *mapSignState) clear() error {
	if err := s.requireIdle(); err != nil {
		return err
	}
	s.clearing = true
	return s.finishClear()
}

func (s *mapSignState) finishClear() error {
	for i := 0; i < len(s.records); i++ {
		r := s.records[i]
		if r == nil {
			continue
		}
		if err := r.retireWithCallerLocals(); err != nil {
			return err
		}
		s.records[i] = nil
	}
	s.records = nil
	s.clearing = false
	return nil
}

func (s *mapSignState) retire() error {
	if s.pendingDestructor != nil {
		if err := s.pendingDestructor.retireWithCallerLocals(); err != nil {
			return err
		}
		s.pendingDestructor = nil
	}
	s.clearing = true
	if err := s.finishClear(); err != nil {
		return err
	}
	s.world = MapSignRef{}
	return nil
}

func (s *mapSignState) initializeCold(construct func(*mapSignRecord) error) error {
	if err := s.requireIdle(); err != nil {
		return err
	}
	for i := 0; i < len(s.records); i++ {
		r := s.records[i]
		if r == nil {
			return errors.New("Sign late initialization reached a NULL slot")
		}
		if r.physical.failure != nil {
			return r.physical.failure
		}
		if r.physical.initialized {
			continue
		}
		if construct == nil {
			return errors.New("map sign: constructor is missing")
		}
		if err := construct(r); err != nil {
			return r.physical.failed(err)
		}
	}
	return nil
}
