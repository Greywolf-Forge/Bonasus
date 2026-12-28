//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
	"errors"
)

type privateMovieTargetConstruction struct {
	owner                                            *PrivateMovie
	process                                          *nap.EffectIssuer
	alpha                                            *presentation.PrivateSceneTargetAlpha
	images                                           *presentation.PrivateSceneTargetImages
	pool                                             *presentation.PrivateSceneImagePool
	allocation                                       *presentation.PrivateSceneTargetAllocation
	camera                                           nap.CurrentCameraReference
	root                                             nap.CurrentAVReference
	width, height, allocationWidth, allocationHeight int32
	oldLens                                          nap.CurrentCameraState
	dx, dy                                           float32
	phase                                            uint8
	pending, blocked                                 error
	executing, clearStarted                          bool
	clearTarget                                      presentation.PrivateSceneTarget
}
type privateMovieTargetError struct {
	call  *privateMovieTargetConstruction
	cause error
}

func (e *privateMovieTargetError) Error() string {
	return "private Movie target constructor: " + e.cause.Error()
}
func (e *privateMovieTargetError) Unwrap() error { return e.cause }
func (e *privateMovieTargetError) Resume() error { return e.call.finish() }
func (f *privateMovieTargetConstruction) stop(err error) error {
	return &privateMovieTargetError{call: f, cause: err}
}
func (f *privateMovieTargetConstruction) block(err error) error { f.blocked = err; return f.stop(err) }

func (s *PrivateMovie) constructTarget() error {
	if s.targetConstruction != nil {
		return errors.New("Movie target constructor retains its captured call")
	}
	s.phase = "movie: create target"
	f := &privateMovieTargetConstruction{owner: s, alpha: presentation.NewPrivateSceneTargetAlpha(),
		images: presentation.NewPrivateSceneTargetImages(),
		width:  s.spec.Width, height: s.spec.Height, camera: s.camera, root: s.root.Borrow()}
	s.targetConstruction = f
	if f.width%2 == 1 {
		f.width++
	}
	return f.finish()
}
func (f *privateMovieTargetConstruction) finish() error {
	if f.phase == 10 {
		return nil
	}
	if f.executing {
		return errors.New("Movie target constructor reentered its captured call")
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
			s.phase = "movie: get image pool"
			var err error
			f.process, err = s.assets.SourceTexturePolicyOwner()
			if err != nil {
				return f.block(err)
			}
			provider, ok := s.renderer.(presentation.PrivateSceneImagePoolProvider)
			if !ok {
				return f.block(errors.New("Movie renderer has no persistent shared image pool"))
			}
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
				f.allocation, err = presentation.AllocatePrivateSceneTarget(f.pool, f.images, f.width, f.height, false)
			}
			f.pending = err
			if err != nil {
				return f.stop(err)
			}
			f.allocationWidth, f.allocationHeight, err = f.allocation.Dimensions()
			if err != nil {
				return f.block(err)
			}
			f.phase = 2
		case 2:
			s.phase = "movie: register target"
			var err error
			s.target, err = s.renderer.CreatePrivateSceneTarget(presentation.PrivateSceneTargetSpec{
				Identity: s.spec.Identity, Width: f.width, Height: f.height,
				AllocationWidth: f.allocationWidth, AllocationHeight: f.allocationHeight,
				Clear: [4]float32{1, 1, 1, 1}, Transparent: false, Images: f.images, Alpha: f.alpha})
			if err != nil {
				return f.block(err)
			}
			if s.target == 0 {
				return f.block(errors.New("Movie native target constructor returned NULL"))
			}
			f.phase = 3
		case 3:
			if err := f.allocation.TargetCreated(s.target); err != nil {
				return f.block(err)
			}
			f.phase = 4
		case 4:
			s.phase = "movie: clear to black"
			var err error
			if f.clearStarted {
				if f.pending != nil {
					resume, ok := f.pending.(interface{ Resume() error })
					if !ok {
						return f.stop(f.pending)
					}
					err = resume.Resume()
				}
			} else {
				f.clearStarted = true
				f.clearTarget = s.target
				receiver, ok := s.renderer.(presentation.PrivateSceneTargetClearSetter)
				if !ok {
					return f.block(&nap.UnsupportedCurrent{Operation: "Movie late raw target clear receiver is unbound"})
				}
				err = receiver.SetPrivateSceneTargetClear(f.clearTarget, [4]float32{0, 0, 0, 1})
			}
			f.pending = err
			if err != nil {
				return f.stop(err)
			}
			f.phase = 5
		case 5:
			s.phase = "movie: set opaque post-processing"
			versions := func() (uint32, uint32, error) {
				device, ok := s.renderer.(presentation.PrivateLeaderheadDevice)
				if !ok {
					return 0, 0, &nap.UnsupportedCurrent{Operation: "Movie fresh postprocess shader capability receiver is unbound"}
				}
				return device.PrivateLeaderheadShaderVersions()
			}
			var err error

			s.postprocess, err = presentation.NewPrivateScenePostprocess(s.target, f.images, s.spec.Width, s.spec.Height, 2, false, versions)
			if err != nil {
				return f.block(err)
			}
			f.phase = 6
		case 6:
			s.phase = "movie: read imported lens"
			var err error
			f.oldLens, err = s.camera.State()
			if err != nil {
				return f.block(err)
			}

			old := f.oldLens.Frustum
			f.dx = float32(pc24.Sub(float64(old[1]), float64(old[0])))
			f.dy = float32(pc24.Sub(float64(old[2]), float64(old[3])))
			f.phase = 7
		case 7:
			s.phase = "movie: set viewport"
			if err := f.camera.SetViewport([4]float32{0, pc24.Int32Ratio(f.width, f.allocationWidth), 1, pc24.OneMinusInt32Ratio(f.height, f.allocationHeight)}); err != nil {
				return f.block(err)
			}
			f.phase = 8
		case 8:
			s.phase = "movie: apply aspect ratio and diagonal lens"
			aspect := pc24.Int32Ratio(f.width, f.height)
			diagonal := pc24.DiagonalFieldOfView(0, f.dx, f.dy, 0)
			hx, hy := pc24.DiagonalLensExtents(diagonal, aspect)
			old := f.oldLens.Frustum
			if err := f.camera.SetFrustum([6]float32{-hx, hx, hy, -hy, old[4], old[5]}, false); err != nil {
				return f.block(err)
			}
			f.phase = 9
		case 9:
			s.phase = "movie: update imported camera"
			if err := s.camera.Update(0, true); err != nil {
				return f.block(err)
			}
			f.phase = 10
			s.targetConstruction = nil
			return nil
		default:
			return f.block(errors.New("invalid Movie target construction phase"))
		}
	}
}
