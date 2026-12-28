//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/window"
)

func (b *worldLink) NonMainScreenPointerBlocked() (bool, error) {
	if b == nil || b.overlay == nil {
		return false, errors.New("world pointer motion has no GFC screen owner")
	}
	return b.overlay.controls.NonMainScreenPointerBlocked()
}

func (b *worldLink) FocusInterfaceGraphicsRoot() error {
	if b == nil || b.geometry == nil || b.stop == nil {
		return errors.New("Interface C0 focus lacks its existing native transport")
	}
	request := geometryRequest{operation: focusWorldGraphicsRoot, reply: make(chan geometryReply, 1)}
	select {
	case b.geometry <- request:
	case <-b.stop:
		return window.ErrClosed
	}

	reply := <-request.reply
	return reply.err
}
