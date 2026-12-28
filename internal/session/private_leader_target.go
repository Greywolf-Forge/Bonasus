//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type privateLeaderTargetConstruction struct {
	owner                             *PrivateLeaderhead
	process                           *nap.EffectIssuer
	alpha                             *presentation.PrivateSceneTargetAlpha
	images                            *presentation.PrivateSceneTargetImages
	pool                              *presentation.PrivateSceneImagePool
	allocation                        *presentation.PrivateSceneTargetAllocation
	camera                            nap.CurrentCameraReference
	root                              nap.CurrentAVReference
	rootArgument                      nap.CurrentAVReference
	width, height                     int32
	allocationWidth, allocationHeight int32
	clear                             [4]float32
	transparent                       bool
	phase                             uint8
	pending, blocked                  error
	executing                         bool
	frameStarted                      bool
	clearStarted                      bool
	imageSetStarted                   bool
	imageArgument                     nap.CurrentTextureReference
	clearTarget                       presentation.PrivateSceneTarget
	lateClear                         [4]float32
	oldLens, newLens                  nap.CurrentCameraState
	fitCamera                         nap.CurrentCameraReference
	diagonalFOV                       float32
	fitFrustum                        [6]float32
}

type privateLeaderTargetConstructionError struct {
	call  *privateLeaderTargetConstruction
	cause error
}

func (e *privateLeaderTargetConstructionError) Error() string {
	return "private Leader target constructor: " + e.cause.Error()
}
func (e *privateLeaderTargetConstructionError) Unwrap() error { return e.cause }
func (e *privateLeaderTargetConstructionError) Resume() error { return e.call.finish() }
func (f *privateLeaderTargetConstruction) stop(err error) error {
	return &privateLeaderTargetConstructionError{call: f, cause: err}
}
func (f *privateLeaderTargetConstruction) block(err error) error {
	f.blocked = err
	return f.stop(err)
}

func (s *PrivateLeaderhead) constructTarget(process *nap.EffectIssuer) error {
	if s.targetConstruction != nil {
		return errors.New("Leader target constructor retains its captured call")
	}
	s.phase = "leader view: create target"
	f := &privateLeaderTargetConstruction{
		owner: s, process: process,
		rootArgument: s.root.Borrow(),
		alpha:        presentation.NewPrivateSceneTargetAlpha(),
		images:       presentation.NewPrivateSceneTargetImages(),
		width:        s.width, height: s.height, clear: [4]float32{1, 1, 1, 1},
	}
	s.targetConstruction = f
	if f.width%2 == 1 {
		f.width++
	}
	f.camera = s.camera
	f.transparent = !s.withBackground
	return f.finish()
}

func (f *privateLeaderTargetConstruction) finish() error {
	if f.phase == 24 {
		return nil
	}
	if f.executing {
		return errors.New("Leader target constructor reentered its captured call")
	}
	if f.blocked != nil {
		return f.stop(f.blocked)
	}
	f.executing = true
	defer func() { f.executing = false }()
	s := f.owner
	for {
		switch f.phase {
		case 0:
			s.phase = "leader view: set target alpha"
			if err := f.alpha.ConstructAccumulator(f.process); err != nil {
				return f.block(err)
			}
			f.phase = 1
		case 1:

			f.root = f.rootArgument
			s.phase = "leader view: get image pool"
			provider, ok := s.renderer.(presentation.PrivateSceneImagePoolProvider)
			if !ok {
				return f.block(errors.New("Leader renderer has no persistent shared image pool"))
			}
			var err error
			f.pool, err = provider.PrivateSceneImagePool(f.process)
			if err != nil {
				return f.block(err)
			}
			if err = f.pool.CheckProcess(f.process); err != nil {
				return f.block(err)
			}
			f.phase = 2
		case 2:
			var err error
			if f.pending != nil {
				resume, ok := f.pending.(interface{ Resume() error })
				if !ok {
					return f.stop(f.pending)
				}
				err = resume.Resume()
			} else {
				f.allocation, err = presentation.AllocatePrivateSceneTarget(f.pool, f.images, f.width, f.height, f.transparent)
			}
			f.pending = err
			if err != nil {
				return f.stop(err)
			}
			f.allocationWidth, f.allocationHeight, err = f.allocation.Dimensions()
			if err != nil {
				return f.block(err)
			}
			f.phase = 3
		case 3:
			s.phase = "leader view: register target"
			var err error
			s.target, err = s.renderer.CreatePrivateSceneTarget(presentation.PrivateSceneTargetSpec{
				Identity: s.spec.Identity, Width: f.width, Height: f.height,
				AllocationWidth: f.allocationWidth, AllocationHeight: f.allocationHeight,
				Clear: f.clear, Transparent: f.transparent, Alpha: f.alpha, Images: f.images,
			})

			if err != nil {
				return f.block(err)
			}
			if s.target == 0 {
				return f.block(errors.New("Leader native target constructor returned NULL"))
			}
			f.phase = 4
		case 4:
			if err := f.allocation.TargetCreated(s.target); err != nil {
				return f.block(err)
			}
			f.phase = 5
		case 5, 6, 7, 8, 9, 10, 11, 12, 13:
			return f.finishLens()
		case 14, 15, 16, 17, 18, 19, 20, 21, 22, 23:
			return f.finishLoader()
		default:
			return f.block(errors.New("invalid Leader target construction phase"))
		}
	}
}
