//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/window"
)

var _ nap.CurrentShaderDrawBackend = (*worldLink)(nil)

func (b *worldLink) ShaderDraw(request nap.CurrentShaderParameterRequest, camera nap.CurrentShaderDrawCamera) (*nap.CurrentShaderParameterResult, error) {
	call := geometryRequest{operation: shaderDrawGeometry, shaderDraw: &request,
		shaderDrawCamera: camera, reply: make(chan geometryReply, 1)}
	select {
	case b.geometry <- call:
	case <-b.stop:
		return nil, window.ErrClosed
	}

	reply := <-call.reply
	return reply.shaderDraw, reply.err
}
