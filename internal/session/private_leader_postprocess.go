//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
)

func (f *privateLeaderTargetConstruction) finishLoader() error {
	s := f.owner
	for {
		switch f.phase {
		case 14:
			s.phase = "leader view: get post-processing resources"
			versions := func() (uint32, uint32, error) {
				device, ok := s.renderer.(presentation.PrivateLeaderheadDevice)
				if !ok {
					return 0, 0, &nap.UnsupportedCurrent{Operation: "leader view: post-processing device query is unavailable"}
				}
				return device.PrivateLeaderheadShaderVersions()
			}
			var err error

			s.postprocess, err = presentation.NewPrivateScenePostprocess(s.target, f.images, s.width, s.height, 2, !s.withBackground, versions)
			if err != nil {
				return f.block(err)
			}
			f.phase = 15
		case 15:
			s.phase = "leader view: retain selected image"
			var err error
			f.imageArgument, err = s.postprocess.Image()
			if err != nil {
				return f.block(err)
			}
			if !f.imageArgument.IsNull() {
				if err = f.imageArgument.Retain(); err != nil {
					return f.block(err)
				}
			}
			f.phase = 16
		case 16:
			s.phase = "leader view: retain independent image"
			var err error
			if f.imageSetStarted {
				if f.pending != nil {
					resume, ok := f.pending.(interface{ Resume() error })
					if !ok {
						return f.stop(f.pending)
					}
					err = resume.Resume()
				}
			} else {
				f.imageSetStarted = true
				err = s.image.SetOwned(f.imageArgument)
			}
			f.pending = err
			if err != nil {
				return f.stop(err)
			}
			f.imageArgument = nap.CurrentTextureReference{}
			f.phase = 17
		case 17:
			if err := s.bindEndCallback(); err != nil {
				return f.block(err)
			}
			f.phase = 18
		case 18:
			s.phase = "leader view: update root"
			root, err := s.sceneRoot()
			if err != nil {
				return f.block(err)
			}
			if err = s.tree.UpdateAndParents(root, nap.CurrentUpdate{Time: 0, VisitHidden: true, Controllers: true}); err != nil {
				return f.block(err)
			}
			f.phase = 19
		case 19:
			s.phase = "leader view: refresh properties"
			root, err := s.sceneRoot()
			if err != nil {
				return f.block(err)
			}
			if err = s.tree.PrepareUnitProperties(root); err != nil {
				return f.block(err)
			}
			f.phase = 20
		case 20:
			s.phase = "leader view: refresh effects"
			root, err := s.sceneRoot()
			if err != nil {
				return f.block(err)
			}
			if err = s.tree.RefreshLightScopes(root); err != nil {
				return f.block(err)
			}
			f.phase = 21
		case 21:
			s.phase = "leader view: advance foreground and background"
			if err := s.advanceActors(); err != nil {
				return f.block(err)
			}
			f.phase = 22
		case 22:
			s.phase = "leader view: select loaded action"
			if err := s.action(0); err != nil {
				return f.block(err)
			}
			f.phase = 23
		case 23:
			s.phase = "leader view: release local foreground"

			if err := s.foregroundLocal.Clear(); err != nil {
				return f.block(err)
			}
			f.phase = 24
			s.targetConstruction = nil
			return nil
		default:
			return f.block(errors.New("invalid Leader loader suffix phase"))
		}
	}
}
