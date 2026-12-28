//go:build bts319 && linux && amd64 && cgo

package session

/*
#cgo linux LDFLAGS: -Wl,--export-dynamic-symbol=rand -Wl,--export-dynamic-symbol=srand -Wl,--version-script=${SRCDIR}/graphics_crt.map
#cgo linux,x5modules LDFLAGS: -Wl,--export-dynamic-symbol=x5_crt_enter -Wl,--export-dynamic-symbol=x5_crt_leave
#include "graphics_crt.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"runtime/cgo"
)

func (c *sessionClient) hasGraphicsCRT() bool {
	if !c.crtChecked {
		p := c.provider
		c.crtBound = p.HasCityGraphics() && C.x5_crt_bound(p.Handle, p.Base) != 0
		c.crtChecked = true
	}
	return c.crtBound
}

func GraphicsParticles(p gamecore.Provider) (*presentation.ParticleProcess, error) {
	if err := Check(p); err != nil {
		return nil, err
	}
	return activeClient.Load().host.particleProcess, nil
}

//export x5GoGraphicsFirst
func x5GoGraphicsFirst(token C.uintptr_t, seed C.uint32_t) C.uint16_t {
	h := cgo.Handle(token).Value().(*services)
	return C.uint16_t(h.graphicsCRT.First(uint32(seed)))
}
