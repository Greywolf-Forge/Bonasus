//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdint.h>
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/platform"
	"errors"
	"fmt"
	"runtime/cgo"
	"sync/atomic"
)

type Progress struct {
	calls   atomic.Uint64
	message atomic.Pointer[string]
}

func (p *Progress) Updates() uint64 { return p.calls.Load() }

//export x5_host_update
func x5_host_update(token C.uintptr_t) {
	s := cgo.Handle(token).Value().(*services)
	if platform.ThreadID() != s.tid || !s.opened || s.closed {
		s.fail(errors.New("SDK update outside its active owner"))
		return
	}
	s.progress.calls.Add(1)
}

func (p *Progress) Message() string {
	if s := p.message.Load(); s != nil {
		return *s
	}
	return ""
}
func (h *services) reportProgress(message string) {
	h.progress.message.Store(&message)
	if h.trace != nil {
		fmt.Fprintln(h.trace, message)
	}
}
func ReportProgress(p gamecore.Provider, message string) error {
	if err := Check(p); err != nil {
		return err
	}
	activeClient.Load().host.reportProgress(message)
	return nil
}

//export x5_host_progress
func x5_host_progress(token C.uintptr_t, message *C.char) {
	if h := mapOwner(token); h != nil && message != nil {
		h.reportProgress(C.GoString(message))
	}
}
