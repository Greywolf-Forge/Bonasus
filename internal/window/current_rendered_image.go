//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "texture.h"
*/
import "C"

import (
	"bonasusx5/internal/nap"
	"errors"
	"math"
	"slices"
	"sync/atomic"
)

type residentRenderedImage struct {
	pool           *GeometryResidency
	texture        nap.CurrentRenderedTextureReference
	native         *C.x5_texture
	width, height  uint32
	nativeFormat   int32
	rendererFormat uint32
	gpuReferences  uint32
	storageReady   atomic.Bool
	payload        *renderedImagePayload
	buffer         *renderedBufferData
}
type renderedImagePayload struct {
	image   *residentRenderedImage
	texture nap.CurrentRenderedTextureReference
	phase   uint8
}
type renderedBufferData struct {
	pool             *GeometryResidency
	texture, surface *residentRenderedImage
	capturedTexture  *residentRenderedImage
	references       uint32
	phase            uint8
	retiring         bool
}
type privateImageError struct {
	cause  error
	resume func() error
}

func (e *privateImageError) Error() string { return e.cause.Error() }
func (e *privateImageError) Unwrap() error { return e.cause }
func (e *privateImageError) Resume() error { return e.resume() }
func (r *residentRenderedImage) ShaderTextureObjectReady() bool {
	return r != nil && r.storageReady.Load()
}
func (r *residentRenderedImage) retainGPU() error {
	if r == nil || r.pool == nil {
		return errors.New("rendered image has no physical owner")
	}
	if err := r.pool.check(); err != nil {
		return err
	}
	if r.native == nil || r.gpuReferences == 0 || r.gpuReferences == math.MaxUint32 {
		return errors.New("rendered image physical reference is dead or exhausted")
	}
	r.gpuReferences++
	return nil
}

func (r *residentRenderedImage) releaseGPUTextureOnOwner() {
	r.gpuReferences--
	if r.gpuReferences != 0 {
		return
	}
	r.storageReady.Store(false)
	if r.native != nil {
		C.x5_texture_drop(r.native)
		r.native = nil
	}
	r.pool.renderedImages = slices.DeleteFunc(r.pool.renderedImages, func(v *residentRenderedImage) bool { return v == r })
}

func (d *renderedImagePayload) BorrowCurrentShaderTextureObject() (nap.CurrentShaderTextureObject, error) {
	if d == nil || d.image == nil || d.image.pool == nil {
		return nil, errors.New("rendered payload has no actual owner")
	}
	reply, err := d.image.pool.dispatchPrivateSceneImage(PrivateSceneImageCall{
		pool: d.image.pool, kind: privateImageBorrowShader, payload: d,
	})
	return reply.Shader, err
}

func (d *renderedImagePayload) borrowCurrentShaderTextureObjectOnOwner() (nap.CurrentShaderTextureObject, error) {
	if d == nil || d.image == nil || d.phase != 0 {
		return nil, errors.New("rendered payload is absent or retiring")
	}
	r := d.image
	if err := r.pool.check(); err != nil {
		return nil, err
	}
	if !r.ShaderTextureObjectReady() {
		return nil, errors.New("rendered payload has no completed native storage")
	}
	return r, nil
}
func (d *renderedImagePayload) DeleteCurrentRenderedTextureData() error {
	if d == nil || d.image == nil || d.image.pool == nil {
		return errors.New("rendered payload terminal has no actual owner")
	}
	_, err := d.image.pool.dispatchPrivateSceneImage(PrivateSceneImageCall{
		pool: d.image.pool, kind: privateImageDeletePayload, payload: d,
	})
	return err
}

func (d *renderedImagePayload) deleteCurrentRenderedTextureDataOnOwner() error {
	if d == nil || d.image == nil {
		return errors.New("rendered payload terminal has no receiver")
	}
	if d.phase == 2 {
		return nil
	}
	if err := d.image.pool.check(); err != nil {
		return &privateImageError{err, d.deleteCurrentRenderedTextureDataOnOwner}
	}
	if d.phase == 0 {

		if err := d.texture.SetRendererData(nil); err != nil {
			return &privateImageError{err, d.deleteCurrentRenderedTextureDataOnOwner}
		}
		d.phase = 1
	}

	d.image.releaseGPUTextureOnOwner()
	d.phase = 2
	return nil
}
func (d *renderedBufferData) RetainCurrentBufferData() error {
	if d == nil || d.pool == nil {
		return errors.New("buffer data has no actual owner")
	}
	_, err := d.pool.dispatchPrivateSceneImage(PrivateSceneImageCall{
		pool: d.pool, kind: privateImageRetainBuffer, bufferData: d,
	})
	return err
}

func (d *renderedBufferData) retainCurrentBufferDataOnOwner() error {
	if d == nil || d.pool == nil {
		return errors.New("buffer data has no renderer owner")
	}
	if err := d.pool.check(); err != nil {
		return err
	}
	if d.retiring || d.references == math.MaxUint32 {
		return errors.New("buffer data is retiring or reference count exhausted")
	}
	d.references++
	return nil
}
func (d *renderedBufferData) ReleaseCurrentBufferData() error {
	if d == nil || d.pool == nil {
		return errors.New("buffer data terminal has no actual owner")
	}
	_, err := d.pool.dispatchPrivateSceneImage(PrivateSceneImageCall{
		pool: d.pool, kind: privateImageReleaseBuffer, bufferData: d,
	})
	return err
}

func (d *renderedBufferData) releaseCurrentBufferDataOnOwner() error {
	if d == nil || d.pool == nil {
		return errors.New("buffer data terminal has no owner")
	}
	if d.phase == 3 {
		return nil
	}
	if err := d.pool.check(); err != nil {
		return &privateImageError{err, d.releaseCurrentBufferDataOnOwner}
	}
	if !d.retiring {
		if d.references == 0 {
			return errors.New("buffer data DEC reached ref0")
		}
		d.references--
		if d.references != 0 {
			return nil
		}
		d.retiring = true
		d.capturedTexture = d.texture
	}
	if d.phase == 0 {
		if d.capturedTexture != nil {
			d.capturedTexture.releaseGPUTextureOnOwner()
		}
		d.phase = 1
	}
	if d.phase == 1 {

		if d.surface != nil {
			d.surface.releaseGPUTextureOnOwner()
		}
		d.phase = 2
	}
	d.phase = 3
	return nil
}

var _ nap.CurrentRenderedTextureData = (*renderedImagePayload)(nil)
var _ nap.Current2DBufferRendererData = (*renderedBufferData)(nil)
var _ nap.CurrentShaderTextureObject = (*residentRenderedImage)(nil)
