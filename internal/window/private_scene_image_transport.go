//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type PrivateSceneImageTransport interface {
	PrivateSceneImageCall(PrivateSceneImageCall) (PrivateSceneImageReply, error)
}

type PrivateSceneImageCall struct {
	pool                    *GeometryResidency
	kind                    privateSceneImageCallKind
	process                 *nap.EffectIssuer
	width, height           uint32
	preferences             nap.SourceTexturePreferences
	buffer                  nap.Current2DBufferReference
	defaultDepth, sameDepth bool
	group                   *privateSceneRenderTargetGroup
	payload                 *renderedImagePayload
	bufferData              *renderedBufferData
	continuation            *privateSceneImageContinuation
}

type PrivateSceneImageReply struct {
	Texture nap.CurrentRenderedTextureReference
	Group   presentation.PrivateSceneRenderTargetGroup
	Shader  nap.CurrentShaderTextureObject
}

type privateSceneImageCallKind uint8

const (
	privateImageCreateTexture privateSceneImageCallKind = iota + 1
	privateImageCreateGroup
	privateImageRetainGroup
	privateImageReleaseGroup
	privateImageDeletePayload
	privateImageRetainBuffer
	privateImageReleaseBuffer
	privateImageBorrowShader
	privateImageResume
)

func (c PrivateSceneImageCall) Terminal() bool {
	if c.pool == nil {
		return false
	}
	switch c.kind {
	case privateImageReleaseGroup:
		return c.group != nil && c.group.pool == c.pool
	case privateImageDeletePayload:
		return c.payload != nil && c.payload.image != nil && c.payload.image.pool == c.pool
	case privateImageReleaseBuffer:
		return c.bufferData != nil && c.bufferData.pool == c.pool
	case privateImageResume:
		return c.continuation != nil && c.continuation.pool == c.pool && c.continuation.reached != nil
	default:
		return false
	}
}

type privateSceneImageContinuation struct {
	pool     *GeometryResidency
	reached  interface{ Resume() error }
	consumed bool
}
