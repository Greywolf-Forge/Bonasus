//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/platform"
	"errors"
	"sync/atomic"

	"bonasusx5/internal/gamecore"
)

type sessionClient struct {
	token                uintptr
	provider             gamecore.Provider
	host                 *services
	crtChecked, crtBound bool
}

var activeClient atomic.Pointer[sessionClient]

func Check(p gamecore.Provider) error {
	v := activeClient.Load()
	if v == nil || v.provider != p || v.host.tid != platform.ThreadID() {
		return errors.New("SDK check outside the current session owner")
	}
	if !v.host.opened || v.host.closed {
		return errors.New("SDK check outside active globals")
	}
	return v.host.err
}
