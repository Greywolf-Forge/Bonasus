//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import "bonasusx5/internal/window"

var _ window.PrivateSceneImageTransport = (*worldLink)(nil)

func (b *worldLink) PrivateSceneImageCall(call window.PrivateSceneImageCall) (window.PrivateSceneImageReply, error) {
	request := geometryRequest{operation: privateSceneImageGeometry, privateSceneImage: call}
	var reply geometryReply
	if call.Terminal() {

		request.reply = make(chan geometryReply, 1)
		b.geometry <- request
		reply = <-request.reply
	} else {
		reply = b.geometryRequest(request)
	}
	return reply.privateSceneImage, reply.err
}
