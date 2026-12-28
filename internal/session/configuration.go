//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdint.h>
*/
import "C"

import (
	"bonasusx5/internal/platform"
	"errors"
	"runtime/cgo"

	"bonasusx5/internal/configfile"
)

func (s *services) changeINIValue(group, key, value string) (bool, error) {
	if s.err != nil {
		return false, s.err
	}
	if s.applicationINI == nil {
		owner, err := configfile.NewSelected(s.catalog.ApplicationINIPath())
		if err != nil {
			return false, err
		}
		s.applicationINI = owner
	}
	return s.applicationINI.Set(group, key, value)
}

//export x5_host_ini_set
func x5_host_ini_set(token C.uintptr_t, group, key, value *C.char) C.int {
	s := cgo.Handle(token).Value().(*services)
	if s.tid != platform.ThreadID() || !s.opened || s.closed {
		s.fail(errors.New("SDK INI preference outside owner"))
		return -1
	}
	if group == nil || key == nil || value == nil {
		s.fail(errors.New("SDK INI preference has a null argument"))
		return -1
	}
	matched, err := s.changeINIValue(C.GoString(group), C.GoString(key), C.GoString(value))
	if err != nil {
		s.fail(err)
		return -1
	}
	return truth(matched)
}

func (s *services) initializeApplicationINI(path string) error {
	if s.applicationINI != nil {
		return errors.New("application INI already has its selected owner")
	}
	owner, err := configfile.NewSelected(path)
	if err != nil {
		return err
	}
	s.applicationINI = owner
	return owner.Reload()
}
