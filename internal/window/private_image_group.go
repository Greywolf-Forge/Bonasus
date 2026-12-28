//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
	"math"
	"slices"
)

type privateSceneRenderTargetGroup struct {
	pool                      *GeometryResidency
	buffer                    nap.Current2DBufferReference
	image                     *residentRenderedImage
	native                    uint64
	state                     privateImageGroupState
	references                uint32
	bufferPending             error
	phase                     uint8
	ready, retiring, selected bool
}

func (p *GeometryResidency) CreatePrivateSceneRenderTargetGroup(buffer nap.Current2DBufferReference,
	useDefaultDepthStencil, createCompatibleDepthStencil bool) (presentation.PrivateSceneRenderTargetGroup, error) {
	reply, err := p.dispatchPrivateSceneImage(PrivateSceneImageCall{
		pool: p, kind: privateImageCreateGroup, buffer: buffer,
		defaultDepth: useDefaultDepthStencil, sameDepth: createCompatibleDepthStencil,
	})
	return reply.Group, err
}

func (p *GeometryResidency) createPrivateSceneRenderTargetGroupOnOwner(buffer nap.Current2DBufferReference,
	useDefaultDepthStencil, createCompatibleDepthStencil bool) (presentation.PrivateSceneRenderTargetGroup, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	if p.w.privateSceneAlpha.frame != nil || p.w.privateSceneScope != nil {
		return nil, errors.New("private group factory overlaps an entered source frame")
	}
	if useDefaultDepthStencil || !createCompatibleDepthStencil {
		return nil, &nap.UnsupportedCurrent{Operation: "private group requires the source false/true compatible-depth-stencil call"}
	}
	data, err := buffer.RendererData()
	if err != nil {
		return nil, err
	}
	d, ok := data.(*renderedBufferData)
	if !ok || d == nil || d.pool != p || d.retiring || d.references == 0 || d.texture == nil || d.texture != d.surface {
		return nil, errors.New("private group requires its actual same-owner rendered buffer")
	}
	image := d.texture
	if !image.ShaderTextureObjectReady() {
		return nil, errors.New("private group image allocation is unfinished")
	}
	width, height, err := buffer.Dimensions()
	if err != nil {
		return nil, err
	}
	if width != image.width || height != image.height {
		return nil, errors.New("private group buffer/image extent mismatch")
	}
	if err = buffer.Retain(); err != nil {
		return nil, err
	}
	group := &privateSceneRenderTargetGroup{pool: p, buffer: buffer, image: image}
	p.privateImageGroups = append(p.privateImageGroups, group)
	group.native, err = p.w.privateImageGroupCreate(image.native)
	if err != nil {
		return group, err
	}
	if group.native == 0 {
		if err = group.deleteUnowned(); err != nil {
			return group, err
		}
		return nil, nil
	}
	group.state, err = p.w.privateImageGroupObserve(group.native)
	if err != nil {
		return group, err
	}
	s := group.state
	if !s.ready || s.image == 0 || s.camera == 0 || s.scenario == 0 || s.target == 0 ||
		s.width != width || s.height != height {
		return group, errors.New("private native group has no complete same-image attachment set")
	}
	group.ready = true
	return group, nil
}
func (g *privateSceneRenderTargetGroup) RetainCurrentRenderTargetGroup() error {
	if g == nil || g.pool == nil {
		return errors.New("private group call has no actual owner")
	}
	_, err := g.pool.dispatchPrivateSceneImage(PrivateSceneImageCall{
		pool: g.pool, kind: privateImageRetainGroup, group: g,
	})
	return err
}

func (g *privateSceneRenderTargetGroup) retainCurrentRenderTargetGroupOnOwner() error {
	if g == nil || g.pool == nil {
		return errors.New("private group retain has no receiver")
	}
	if err := g.pool.check(); err != nil {
		return err
	}
	if g.retiring || !g.ready || g.native == 0 || g.references == math.MaxUint32 {
		return errors.New("private group cannot be retained in its present state")
	}
	g.references++
	return nil
}
func (g *privateSceneRenderTargetGroup) ReleaseCurrentRenderTargetGroup() error {
	if g == nil || g.pool == nil {
		return errors.New("private group call has no actual owner")
	}
	_, err := g.pool.dispatchPrivateSceneImage(PrivateSceneImageCall{
		pool: g.pool, kind: privateImageReleaseGroup, group: g,
	})
	return err
}

func (g *privateSceneRenderTargetGroup) releaseCurrentRenderTargetGroupOnOwner() error {
	if g == nil || g.pool == nil {
		return errors.New("private group release has no receiver")
	}
	if g.phase == 2 {
		return nil
	}
	if err := g.pool.check(); err != nil {
		return &privateImageError{err, g.releaseCurrentRenderTargetGroupOnOwner}
	}
	if !g.retiring {
		if g.references == 0 {
			return errors.New("private group DEC reached ref0")
		}
		g.references--
		if g.references != 0 {
			return nil
		}
		g.retiring = true
	}
	return g.finishRelease()
}
func (g *privateSceneRenderTargetGroup) deleteUnowned() error {
	if g.references != 0 {
		return errors.New("private factory cleanup reached an owned group")
	}
	g.retiring = true
	return g.finishRelease()
}
func (g *privateSceneRenderTargetGroup) finishRelease() error {
	if err := g.pool.check(); err != nil {
		return &privateImageError{err, g.finishRelease}
	}
	if g.phase == 0 {
		if g.native != 0 {
			freed, err := g.pool.w.privateImageGroupFree(g.native)
			if freed {
				g.native = 0
				g.ready = false
			}
			if err != nil {
				return &privateImageError{err, g.finishRelease}
			}
			if !freed {
				return &privateImageError{errors.New("native group remains selected or live"), g.finishRelease}
			}
		}
		g.phase = 1
	}
	if g.phase == 1 {
		if err := resumePrivateImageCall(&g.bufferPending, g.buffer.Release); err != nil {
			return &privateImageError{err, g.finishRelease}
		}
		g.phase = 2
	}
	g.pool.privateImageGroups = slices.DeleteFunc(g.pool.privateImageGroups, func(v *privateSceneRenderTargetGroup) bool { return v == g })
	return nil
}

func resumePrivateImageCall(pending *error, call func() error) error {
	if *pending != nil {
		next, ok := (*pending).(interface{ Resume() error })
		if !ok {
			return *pending
		}
		*pending = next.Resume()
	} else {
		*pending = call()
	}
	return *pending
}

func (p *GeometryResidency) closeRenderedImageFactoryPrefixes() error {
	for _, g := range slices.Clone(p.privateImageGroups) {
		if g.references != 0 {
			return errors.New("private image group still has a source owner")
		}
		if err := g.deleteUnowned(); err != nil {
			return err
		}
	}
	for _, r := range slices.Clone(p.renderedImages) {
		if r.payload != nil && r.payload.phase != 2 {
			refs, err := r.texture.ReferenceCount()
			if err != nil {
				return err
			}
			if refs != 0 {
				return errors.New("rendered image still has its actual logical owner")
			}
			if err := r.texture.DeleteUnowned(); err != nil {
				return err
			}
		}
	}
	if len(p.renderedImages) != 0 {
		return errors.New("rendered image still has physical effect/display references")
	}
	return nil
}
