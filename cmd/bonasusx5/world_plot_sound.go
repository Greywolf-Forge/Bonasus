//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/session"
	"bonasusx5/internal/terrain"
	"bonasusx5/internal/window"
)

type plotSoundReceiver func(terrain.PlotSoundRequest) error

func (b *worldLink) plotSoundReceiver(p gamecore.Provider) plotSoundReceiver {
	return func(source terrain.PlotSoundRequest) error {
		select {
		case <-b.stop:
			return window.ErrClosed
		default:
		}
		return session.ReceivePlotSound(p, source)
	}
}

func (b *worldLink) requestPlotSound(source terrain.PlotSoundRequest, geometry func(geometryRequest), text func(textWidthQuery)) error {
	if b == nil || b.plotCallbacks == nil || b.plotCallbacksClosed == nil || geometry == nil || text == nil {
		return errors.New("Plot SOUND lacks its existing WORLD rendezvous")
	}
	start := b.profiler.simStart()
	defer b.profiler.plotSoundRequestEnd(start)
	return b.requestPlotCallback(plotCallbackRequest{kind: plotCallbackSound, source: source, reply: make(chan error, 1)}, nil, geometry, text)
}
