//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

func (f *privateLeaderTargetConstruction) initializeFrame() error {
	var err error
	if f.frameStarted {
		if f.pending == nil {
			return nil
		}
		resume, ok := f.pending.(interface{ Resume() error })
		if !ok {
			return f.stop(f.pending)
		}
		err = resume.Resume()
	} else {
		f.frameStarted = true
		receiver, ok := f.owner.renderer.(presentation.PrivateSceneTargetFrameInitializer)
		if !ok {
			return f.block(&nap.UnsupportedCurrent{Operation: "leader view: initial target frame handler is missing"})
		}
		err = receiver.InitializePrivateSceneTargetFrame(f.owner.target)
	}
	f.pending = err
	if err != nil {
		return f.stop(err)
	}
	return nil
}

func (f *privateLeaderTargetConstruction) setViewport() error {
	return f.camera.SetViewport([4]float32{0,
		pc24.Int32Ratio(f.width, f.allocationWidth), 1,
		pc24.OneMinusInt32Ratio(f.height, f.allocationHeight)})
}

func (f *privateLeaderTargetConstruction) finishLens() error {
	s := f.owner
	for {
		switch f.phase {
		case 5:
			s.phase = "leader view: render initial target frame"
			if err := f.initializeFrame(); err != nil {
				return err
			}
			f.phase = 6
		case 6:
			s.phase = "leader view: get original viewport"
			if err := f.setViewport(); err != nil {
				return f.block(err)
			}
			f.phase = 7
		case 7:
			s.phase = "leader view: read imported lens"
			var err error
			f.oldLens, err = s.camera.State()
			if err != nil {
				return f.block(err)
			}
			lens := f.oldLens.Frustum
			f.diagonalFOV = pc24.DiagonalFieldOfView(lens[0], lens[1], lens[2], lens[3])
			f.phase = 8
		case 8:
			s.phase = "leader view: get target viewport"
			if err := f.setViewport(); err != nil {
				return f.block(err)
			}
			f.phase = 9
		case 9:
			s.phase = "leader view: set diagonal field of view"
			aspect := pc24.Int32Ratio(f.width, f.height)
			hx, hy := pc24.DiagonalLensExtents(f.diagonalFOV, aspect)
			if err := f.camera.SetFrustum([6]float32{-hx, hx, hy, -hy,
				f.oldLens.Frustum[4], f.oldLens.Frustum[5]}, false); err != nil {
				return f.block(err)
			}
			f.phase = 10
		case 10:
			s.phase = "leader view: fit imported view"
			f.fitCamera = s.camera
			var err error
			f.newLens, err = f.fitCamera.State()
			if err != nil {
				return f.block(err)
			}
			f.fitFrustum = nap.FitPortraitFrustum(f.oldLens.Frustum, f.newLens.Frustum, s.withBackground)
			f.phase = 11
		case 11:
			s.phase = "leader view: apply fitted lens"
			if err := f.fitCamera.SetFrustum(f.fitFrustum, f.newLens.Orthographic); err != nil {
				return f.block(err)
			}
			f.phase = 12
		case 12:
			s.phase = "leader view: update imported camera"
			if err := s.camera.Update(0, true); err != nil {

				return f.block(err)
			}
			f.phase = 13
		case 13:
			s.phase = "leader view: clear target"
			if err := f.setLateClear(); err != nil {
				return err
			}
			f.phase = 14
		case 14:
			return f.finishLoader()
		default:
			return f.block(errors.New("invalid Leader lens construction phase"))
		}
	}
}
