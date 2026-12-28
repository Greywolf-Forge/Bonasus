//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/session"
	"bonasusx5/internal/terrain"
	"bonasusx5/internal/window"
)

func (b *worldLink) plotEffectReceiver(p gamecore.Provider) plotEffectReceiver {
	return func(source terrain.PlotEffectRequest, observe terrain.PlotEffectObservation) error {
		select {
		case <-b.stop:
			return window.ErrClosed
		default:
		}
		return session.ReceivePlotEffect(p, source, observe)
	}
}
