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

	"bonasusx5/internal/gamecore"
)

func (s *services) isModem() (bool, error) {
	if s.modem != nil {
		return *s.modem, nil
	}
	if s.catalog == nil {
		return false, errors.New("network bandwidth has no selected BTS INI")
	}
	switch s.catalog.Bandwidth() {
	case "modem":
		return true, nil
	case "broadband":
		return false, nil
	default:
		return false, errors.New("network bandwidth requires CONFIG.Bandwidth=modem or broadband in the selected BTS INI")
	}
}
func IsModem(p gamecore.Provider) (bool, error) {
	if e := Check(p); e != nil {
		return false, e
	}
	return activeClient.Load().host.isModem()
}

//export x5_host_modem
func x5_host_modem(token C.uintptr_t, set C.int, value C.int) C.int {
	s := cgo.Handle(token).Value().(*services)
	if s.tid != platform.ThreadID() || !s.opened || s.closed {
		s.fail(errors.New("SDK network preference outside owner"))
		return 0
	}
	if s.err != nil {
		return 0
	}
	if set != 0 {
		s.setModem(value != 0)
		return 0
	}
	v, e := s.isModem()
	if e != nil {
		s.fail(e)
		return 0
	}
	return truth(v)
}

func (s *services) setModem(value bool) {
	if s.err == nil {
		s.modem = &value
	}
}
