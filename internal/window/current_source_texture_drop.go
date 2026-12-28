//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"

	"bonasusx5/internal/nap"
)

type sourceTextureDrop struct {
	context            *sourceTextureDropContext
	references         uint32
	path               sourceTextureDropPath
	iterating, drawing bool
}

type sourceTextureDropObserver interface {
	SourceTextureReleaseDiagnostics() bool
	SourceTextureReleaseTail() (incarnation uint32, ordinal uint64, known bool)
}

type sourceTextureDropContext struct {
	cause                    nap.CurrentSourceTextureReleaseDiagnostic
	progress                 DrawProgress
	ordinal                  uint64
	incarnation              uint32
	tailKnown, progressKnown bool
}

func (r *residentSourceTexture) SourceTextureReleaseDiagnostics() bool {
	if r == nil || r.pool == nil || r.released.Load() {
		return false
	}
	b := r.pool.sourceTextureRelease.binding.Load()
	return b != nil && b.diagnostics
}

func (r *residentSourceTexture) ObserveSourceTextureRelease(cause nap.CurrentSourceTextureReleaseDiagnostic) {
	if r.SourceTextureReleaseDiagnostics() {
		r.pendingDrop.Store(&sourceTextureDropContext{cause: cause})
	}
}

var _ nap.CurrentSourceTextureReleaseObserver = (*residentSourceTexture)(nil)

func (r *residentSourceTexture) sourceTextureDropContext(path sourceTextureDropPath) *sourceTextureDropContext {
	ctx := r.pendingDrop.Swap(nil)
	if path == sourceDropPoolClose {

		return nil
	}
	binding := r.pool.sourceTextureRelease.binding.Load()
	if binding == nil || !binding.diagnostics {
		return ctx
	}
	observer, ok := binding.transport.(sourceTextureDropObserver)
	if !ok {
		return ctx
	}
	if ctx == nil {
		ctx = &sourceTextureDropContext{}
	}

	ctx.incarnation, ctx.ordinal, ctx.tailKnown = observer.SourceTextureReleaseTail()

	progress, err := r.pool.w.DrawProgress()
	ctx.progress, ctx.progressKnown = progress, err == nil
	return ctx
}

type sourceTextureDropPath uint8

const (
	sourceDropDirect sourceTextureDropPath = iota + 1
	sourceDropReceiver
	sourceDropPoolClose
)

func (drop sourceTextureDrop) diagnostic() string {
	var path string
	switch drop.path {
	case sourceDropDirect:
		path = "direct"
	case sourceDropReceiver:
		path = "receiver"
	case sourceDropPoolClose:
		path = "pool_close"
	default:
		return ""
	}
	detail := fmt.Sprintf(" drop_path=%s gpu_refs_before_drop=%d drop_iterating=%t drop_drawing=%t",
		path, drop.references, drop.iterating, drop.drawing)
	ctx := drop.context
	if ctx == nil {
		return detail + " drop_tail_known=false drop_progress_known=false drop_reason_known=false"
	}
	detail += fmt.Sprintf(" drop_tail_known=%t drop_progress_known=%t", ctx.tailKnown, ctx.progressKnown)
	if ctx.tailKnown {
		detail += fmt.Sprintf(" drop_incarnation=%d drop_ordinal=%d", ctx.incarnation, ctx.ordinal)
	}
	if ctx.progressKnown {
		detail += fmt.Sprintf(" drop_begun=%d drop_completed=%d", ctx.progress.Begun, ctx.progress.Completed)
	}
	cause := ctx.cause
	if cause.Reason == "" {
		return detail + " drop_reason_known=false"
	}
	detail += fmt.Sprintf(" drop_reason_known=true drop_reason=%s drop_source_id=%s drop_resident_id=%s drop_replacement_id=%s",
		cause.Reason, cause.SourceID, cause.ResidentID, cause.ReplacementID)
	return detail
}
