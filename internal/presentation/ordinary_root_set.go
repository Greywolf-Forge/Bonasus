package presentation

import (
	"bonasusx5/internal/nap"
	"errors"
)

type OrdinaryRootSet struct {
	roots   []nap.CurrentImportIdentity
	members map[nap.CurrentImportIdentity]struct{}
}

func NewOrdinaryRootSet(roots []nap.CurrentImportIdentity) (*OrdinaryRootSet, error) {
	s := &OrdinaryRootSet{
		roots:   append([]nap.CurrentImportIdentity(nil), roots...),
		members: make(map[nap.CurrentImportIdentity]struct{}, len(roots)),
	}
	for _, id := range s.roots {
		if id.IsNull() {
			return nil, errors.New("model root set contains an unconstructed identity")
		}
		if _, ok := s.members[id]; ok {
			return nil, errors.New("model root set repeats an instance identity")
		}
		s.members[id] = struct{}{}
	}
	return s, nil
}

func (s *OrdinaryRootSet) Len() int {
	if s == nil {
		return 0
	}
	return len(s.roots)
}

func (s *OrdinaryRootSet) Has(id nap.CurrentImportIdentity) bool {
	if s == nil {
		return false
	}
	_, ok := s.members[id]
	return ok
}

func (s *OrdinaryRootSet) Equal(roots []nap.CurrentImportIdentity) bool {
	if s == nil || len(s.roots) != len(roots) {
		return false
	}
	for i, id := range roots {
		if s.roots[i] != id {
			return false
		}
	}
	return true
}
