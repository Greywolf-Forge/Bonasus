//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
	"bonasusx5/internal/window"
)

type plotCallbackKind uint8

const (
	plotCallbackSound plotCallbackKind = iota
	plotCallbackEffect
)

type plotCallbackRequest struct {
	kind   plotCallbackKind
	source terrain.PlotSoundRequest
	effect terrain.PlotEffectRequest
	port   *plotEffectPort
	reply  chan error
}

type plotCallbackReceivers struct {
	sound  plotSoundReceiver
	effect plotEffectReceiver
}

func (b *worldLink) plotCallbackReceivers(p gamecore.Provider) plotCallbackReceivers {
	return plotCallbackReceivers{sound: b.plotSoundReceiver(p), effect: b.plotEffectReceiver(p)}
}

func (r plotCallbackRequest) answer(receive plotCallbackReceivers) {
	var err error
	switch r.kind {
	case plotCallbackSound:
		if receive.sound == nil {
			err = errors.New("Plot SOUND has no current SDK receiver")
		} else {
			err = receive.sound(r.source)
		}
	case plotCallbackEffect:
		err = r.receiveEffect(receive.effect)
	default:
		err = errors.New("Plot callback has an unknown operation")
	}
	r.reply <- err
}

func (b *worldLink) servicePendingPlotCallback(handle func(plotCallbackRequest)) {
	select {
	case request := <-b.plotCallbacks:
		handle(request)
	default:
	}
}

func (b *worldLink) requestPlotCallback(request plotCallbackRequest, observe terrain.PlotEffectObservation, geometry func(geometryRequest), text func(textWidthQuery)) error {
	if b == nil || b.plotCallbacks == nil || b.plotCallbacksClosed == nil || request.reply == nil || geometry == nil || text == nil {
		return errors.New("Plot callback lacks its existing WORLD rendezvous")
	}
	if request.kind == plotCallbackEffect && (request.port == nil || observe == nil) {
		return errors.New("Plot EFFECT lacks its Window observation")
	}
	select {
	case <-b.stop:
		return window.ErrClosed
	case <-b.plotCallbacksClosed:
		return window.ErrClosed
	default:
	}
	submit, stopped, closed := b.plotCallbacks, b.stop, b.plotCallbacksClosed
	var result <-chan error
	var observations <-chan plotEffectObservationCall
	for {
		select {
		case submit <- request:
			submit, stopped, closed = nil, nil, nil
			result = request.reply
			if request.kind == plotCallbackEffect {
				observations = request.port.observations
			}
		case err := <-result:
			return err
		case call := <-observations:
			b.answerPlotEffectObservation(call, observe, geometry, text)
		case request := <-b.geometry:
			geometry(request)
		case query := <-b.textWidths:
			text(query)
		case <-stopped:
			return window.ErrClosed
		case <-closed:
			return window.ErrClosed
		}
	}
}
