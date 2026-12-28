//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
	"math"
)

func privateSceneTargetDimensions(width, height int32) (int32, int32, error) {
	w, h := float32(width), float32(height)
	if w <= 0 || h <= 0 || float64(w) > math.MaxInt32 || float64(h) > math.MaxInt32 {
		return 0, 0, errors.New("private target F32 dimensions leave the admitted signed profile")
	}
	wi, hi := int32(w), int32(h)
	if wi&1 != 0 {
		if wi == math.MaxInt32 {
			return 0, 0, errors.New("private target width overflows its source signed field")
		}
		wi++
	}
	return wi, hi, nil
}

type privateSceneTargetConstruction struct {
	owner            *PrivateScene
	process          *nap.EffectIssuer
	pool             *presentation.PrivateSceneImagePool
	allocation       *presentation.PrivateSceneTargetAllocation
	phase            uint8
	pending, blocked error
	executing        bool
}
type privateSceneTargetConstructionError struct {
	call  *privateSceneTargetConstruction
	cause error
}

func (e *privateSceneTargetConstructionError) Error() string {
	return "private target constructor: " + e.cause.Error()
}
func (e *privateSceneTargetConstructionError) Unwrap() error { return e.cause }
func (e *privateSceneTargetConstructionError) Resume() error { return e.call.finish() }
func (f *privateSceneTargetConstruction) stop(err error) error {
	return &privateSceneTargetConstructionError{call: f, cause: err}
}
func (f *privateSceneTargetConstruction) block(err error) error { f.blocked = err; return f.stop(err) }

func (s *PrivateScene) constructTarget(process *nap.EffectIssuer) error {
	if s.targetConstruction != nil {
		return errors.New("private target constructor retains its captured call")
	}
	s.targetAlpha = presentation.NewPrivateSceneTargetAlpha()
	s.targetImages = presentation.NewPrivateSceneTargetImages()
	s.targetConstruction = &privateSceneTargetConstruction{owner: s, process: process}
	return s.targetConstruction.finish()
}
func (f *privateSceneTargetConstruction) finish() error {
	if f.phase == 7 {
		return nil
	}
	if f.executing {
		return errors.New("private target constructor reentered its captured call")
	}
	if f.blocked != nil {
		return f.stop(f.blocked)
	}
	f.executing = true
	defer func() { f.executing = false }()
	s := f.owner
	for f.phase < 7 {
		switch f.phase {
		case 0:
			s.phase = "scene setup: get image pool"
			provider, ok := s.renderer.(presentation.PrivateSceneImagePoolProvider)
			if !ok {
				return f.block(errors.New("private scene renderer has no persistent shared image pool"))
			}
			var err error
			f.pool, err = provider.PrivateSceneImagePool(f.process)
			if err != nil {
				return f.block(err)
			}
			if err = f.pool.CheckProcess(f.process); err != nil {
				return f.block(err)
			}
			f.phase = 1
		case 1:
			var err error
			if f.pending != nil {
				resume, ok := f.pending.(interface{ Resume() error })
				if !ok {
					return f.stop(f.pending)
				}
				err = resume.Resume()
			} else {
				f.allocation, err = presentation.AllocatePrivateSceneTarget(f.pool, s.targetImages, s.spec.Width, s.spec.Height, s.spec.Show == 0)
			}
			f.pending = err
			if err != nil {
				return f.stop(err)
			}
			s.allocationWidth, s.allocationHeight, err = f.allocation.Dimensions()
			if err != nil {
				return f.block(err)
			}
			f.phase = 2
		case 2:
			s.phase = "scene setup: create target"
			var err error
			s.target, err = s.renderer.CreatePrivateSceneTarget(presentation.PrivateSceneTargetSpec{
				Identity: s.spec.Identity, Width: s.spec.Width, Height: s.spec.Height,
				AllocationWidth: s.allocationWidth, AllocationHeight: s.allocationHeight,
				Display: presentation.NewPrivateSceneImageDisplay(
					[2]int32{s.spec.Width, s.spec.Height}, [2]int32{s.spec.Width, s.spec.Height}),
				Clear: s.clearColor(), Transparent: s.spec.Show == 0, Alpha: s.targetAlpha, Images: s.targetImages})
			if err != nil {
				return f.block(err)
			}
			if s.target == 0 {
				return f.block(errors.New("private target constructor returned NULL"))
			}
			f.phase = 3
		case 3:
			if err := f.allocation.TargetCreated(s.target); err != nil {
				return f.block(err)
			}
			f.phase = 4
		case 4:
			s.phase = "scene setup: set viewport and camera lens"
			if err := s.initializeCamera(); err != nil {
				return f.block(err)
			}
			if s.spec.Show == 4 {
				s.distance += s.distance
			}
			s.constructed = true
			f.phase = 5
		case 5:
			s.phase = "scene setup: refresh constructed scene"
			if err := s.advance(0); err != nil {
				return f.block(err)
			}
			f.phase = 6
		case 6:
			s.phase = "live"
			previous := s.failure
			s.failure = nil
			if previous != nil && s.host != nil && s.host.privateScenes != nil && s.host.privateScenes.failure == previous {
				s.host.privateScenes.failure = nil
			}
			f.phase = 7
		}
	}
	return nil
}
