// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"errors"
)

type PrivateSceneTargetAllocation struct {
	pool                            *PrivateSceneImagePool
	images                          *PrivateSceneTargetImages
	initialWidth, initialHeight     int32
	width, height                   int32
	candidateWidth, candidateHeight uint32
	transparent, powerOfTwo         bool
	acquire                         *PrivateSceneImageAcquire
	temporary                       nap.CurrentRenderedTextureReference
	group                           PrivateSceneRenderTargetGroup
	phase                           uint8
	pending, blocked                error
	executing, registered           bool
}

func AllocatePrivateSceneTarget(pool *PrivateSceneImagePool, images *PrivateSceneTargetImages, width, height int32, transparent bool) (*PrivateSceneTargetAllocation, error) {
	if err := pool.available(); err != nil {
		return nil, err
	}
	image, err := images.Texture()
	if err != nil {
		return nil, err
	}
	group, err := images.Group()
	if err != nil {
		return nil, err
	}
	if !image.IsNull() || group != nil {
		return nil, errors.New("private target allocation requires its constructor NULL members")
	}
	f := &PrivateSceneTargetAllocation{pool: pool, images: images, initialWidth: width, initialHeight: height, width: width, height: height, transparent: transparent}
	pool.callers[f] = struct{}{}
	return f, f.finish()
}
func (f *PrivateSceneTargetAllocation) Dimensions() (int32, int32, error) {
	if f == nil || f.phase != 10 {
		return 0, 0, errors.New("private target allocation has not completed")
	}
	return f.width, f.height, nil
}
func (f *PrivateSceneTargetAllocation) Pending() bool { return f != nil && !f.registered }

func (f *PrivateSceneTargetAllocation) TargetCreated(target PrivateSceneTarget) error {
	if f == nil || f.phase != 10 || target == 0 {
		return errors.New("private allocation has no completed native target owner")
	}
	if f.registered {
		return nil
	}
	delete(f.pool.callers, f)
	f.registered = true
	return nil
}
func (f *PrivateSceneTargetAllocation) stopped(err error) error {
	return &PrivateSceneImageError{operation: "render target allocation", cause: err, resume: f.finish}
}
func (f *PrivateSceneTargetAllocation) stopRead(err error) error {
	f.blocked = err
	return f.stopped(err)
}

func privateSceneNextPowerOfTwo(v uint32) uint32 {
	v--
	v |= v >> 1
	v |= v >> 2
	v |= v >> 4
	v |= v >> 8
	v |= v >> 16
	return v + 1
}
func (f *PrivateSceneTargetAllocation) finish() error {
	if f.phase == 10 {
		return nil
	}
	if f.executing {
		return errors.New("private target allocation reentered its captured call")
	}
	if f.blocked != nil {
		return f.stopped(f.blocked)
	}
	f.executing = true
	defer func() { f.executing = false }()
	for f.phase < 10 {
		switch f.phase {
		case 0:
			if f.width <= 1 || f.height <= 1 {
				f.width = f.initialWidth
				f.height = f.initialHeight
				f.phase = 8
			} else {
				f.phase = 1
			}
		case 1:
			if err := privateSceneImageCall(&f.pending, func() error {
				f.candidateWidth = uint32(f.width)
				f.candidateHeight = uint32(f.height)
				if f.powerOfTwo {
					f.candidateWidth = privateSceneNextPowerOfTwo(f.candidateWidth)
					f.candidateHeight = privateSceneNextPowerOfTwo(f.candidateHeight)
				}
				var err error
				f.acquire, err = f.pool.Acquire(f.candidateWidth, f.candidateHeight, f.transparent)
				return err
			}); err != nil {
				return f.stopped(err)
			}
			var err error
			f.temporary, err = f.acquire.Texture()
			if err != nil {
				return f.stopRead(err)
			}
			f.phase = 2
		case 2:
			if err := privateSceneImageCall(&f.pending, func() error { return f.images.SetRenderedTexture(f.temporary) }); err != nil {
				return f.stopped(err)
			}
			f.phase = 3
		case 3:
			if !f.temporary.IsNull() {
				if err := privateSceneImageCall(&f.pending, f.temporary.Release); err != nil {
					return f.stopped(err)
				}
			}
			f.phase = 4
		case 4:
			if !f.temporary.IsNull() {
				if f.powerOfTwo {
					f.width = int32(f.candidateWidth)
					f.height = int32(f.candidateHeight)
				}
				f.phase = 5
			} else if !f.powerOfTwo {
				f.powerOfTwo = true
				f.phase = 1
			} else {
				f.width >>= 1
				f.height >>= 1
				f.powerOfTwo = false
				f.phase = 0
			}
			f.acquire = nil
		case 5:
			buffer, err := f.temporary.Buffer()
			if err != nil {
				return f.stopRead(err)
			}
			f.group, err = f.pool.renderer.CreatePrivateSceneRenderTargetGroup(buffer, false, true)
			if err != nil {
				return f.stopRead(err)
			}
			f.phase = 6
		case 6:
			if err := privateSceneImageCall(&f.pending, func() error { return f.images.SetRenderTargetGroup(f.group) }); err != nil {
				return f.stopped(err)
			}
			f.phase = 10
		case 8:
			if err := privateSceneImageCall(&f.pending, func() error { return f.pool.Sweep(5) }); err != nil {
				return f.stopped(err)
			}
			f.phase = 9
		case 9:
			return f.stopRead(errors.New("private target allocation completed sweep5; renderer+84.v14 device reset is unbound"))
		}
	}
	return nil
}
