//go:build bts319 && linux && amd64 && cgo

package session

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

func (s *PrivateScene) RequestDraw() error {
	if err := s.check(); err != nil {
		return err
	}
	if s.terminal {
		return errors.New("private dirty store after terminal")
	}
	s.redraw = true
	return nil
}

func (s *PrivateScene) Advance(seconds float32) (err error) {
	if err = s.check(); err != nil {
		return err
	}
	if s.failure != nil {
		return s.failure
	}
	if !s.constructed || s.terminal || s.detached {
		return errors.New("private TIME requires its completed live constructor")
	}
	if seconds < 0 || math.IsNaN(float64(seconds)) || math.IsInf(float64(seconds), 0) {
		return errors.New("private TIME has no finite presented interval")
	}
	defer func() {
		if err != nil {
			s.failure = fmt.Errorf("PrivateScene %s: %w", s.phase, err)
			err = s.failure
		}
	}()
	return s.advance(seconds)
}

func (s *PrivateScene) advance(dt float32) error {
	s.phase = "scene frame: check graphics level"
	if s.elapsed > 0 {
		if s.host.graphicsLevel == nil {
			return errors.New("private update has no actual bound GraphicsLevel")
		}
		if *s.host.graphicsLevel > 0 {
			if !s.redraw {
				return nil
			}
			dt = 0
		}
	}
	if err := s.advanceKeyboard(dt); err != nil {
		return err
	}
	s.elapsed = float32(pc24.Add(float64(s.elapsed), float64(dt)))
	if s.spec.Show != 0 {
		s.delay = max(float32(0), float32(pc24.Sub(float64(s.delay), float64(dt))))
		if s.delay == 0 {
			for s.yaw < -180 {
				s.yaw = float32(pc24.Add(float64(s.yaw), 360))
			}
			for s.yaw > 180 {
				s.yaw = float32(pc24.Sub(float64(s.yaw), 360))
			}
			if s.yaw < -35 {
				s.descending = false
			} else if s.yaw > 35 {
				s.descending = true
			}
			if s.descending {
				s.speed = float32(pc24.Sub(float64(s.speed), float64(dt)))
			} else {
				s.speed = float32(pc24.Add(float64(s.speed), float64(dt)))
			}
			s.speed = privateSceneClamp(s.speed, -3, 3)
			if !s.spec.NoRotate {
				s.yaw = float32(pc24.Add(pc24.Mul(float64(s.speed), float64(dt)), float64(s.yaw)))
			}
		} else {
			s.speed = 0
		}
	}
	if !s.leftDown && s.rate != 0 {
		s.phase = "scene frame: rotate and update art"
		s.angle = float32(pc24.Add(pc24.Mul(float64(dt), float64(s.rate)), float64(s.angle)))
		art, err := s.artRoot()
		if err != nil {
			return err
		}
		local, err := s.tree.Local(art)
		if err != nil {
			return err
		}
		local.Rotation = privateSceneRotationZ(s.angle)
		if err := s.tree.SetLocal(art, local); err != nil {
			return err
		}
		if err := s.updateModel(art, 0, true); err != nil {
			return err
		}
	}
	s.phase = "scene frame: advance actor"
	if actor := s.actor.Borrow(); actor != nil {
		if err := actor.AdvanceWithReceiver(float64(s.elapsed), nil); err != nil {
			return err
		}
	}
	root, err := s.sceneRoot()
	if err != nil {
		return err
	}
	s.phase = "scene frame: update scene"
	if err := s.updateModel(root, s.elapsed, true); err != nil {
		return err
	}
	s.phase = "scene frame: publish palette"
	var model presentation.PrivateSceneModelInputs
	if err := s.publishPrimary(&model); err != nil {
		return err
	}
	s.phase = "scene frame: orbit and zoom"
	if err := s.orbitCamera(); err != nil {
		return err
	}
	s.phase = "scene frame: draw target"
	if err := s.draw(model); err != nil {
		return err
	}
	s.redraw = false
	s.phase = "live"
	return nil
}

func (s *PrivateScene) publishPrimary(model *presentation.PrivateSceneModelInputs) error {
	primary, err := s.palette.PrimaryColor(s.palette.palette)
	if err != nil {
		return err
	}
	rgba, err := InfoColor(s.provider, primary)
	if err != nil {
		return err
	}
	var rgb [12]byte
	for i := range 3 {
		binary.LittleEndian.PutUint32(rgb[i*4:], math.Float32bits(rgba[i]))
	}
	if _, err := s.assets.UpdateShaderGlobal("f3TeamColor", 12, rgb[:]); err != nil {
		return err
	}

	var packed uint32
	for _, i := range [4]int{3, 0, 1, 2} {
		scaled := pc24.Mul(float64(rgba[i]), 255)
		if math.IsNaN(scaled) || math.IsInf(scaled, 0) || scaled < -2147483648 || scaled > 2147483647 {
			return &nap.UnsupportedCurrent{Operation: "private primary color exceeds its qualified truncating conversion after RGB publication"}
		}
		packed = packed<<8 | uint32(uint8(int32(math.Trunc(scaled))))
	}
	var argb [4]byte
	binary.LittleEndian.PutUint32(argb[:], packed)
	_, err = s.assets.UpdateShaderGlobal("dwTeamColor", 4, argb[:])
	if err == nil {
		model.Primary = rgba
	}
	return err
}

func (s *PrivateScene) draw(model presentation.PrivateSceneModelInputs) error {
	root, err := s.sceneRoot()
	if err != nil {
		return err
	}
	state, err := s.camera.State()
	if err != nil {
		return err
	}
	world, err := s.camera.World()
	if err != nil {
		return err
	}
	view := nap.CurrentShaderDrawCamera{Eye: world.Translation, Basis: world.Rotation, Frustum: state.Frustum, PerspectiveKnown: true, Perspective: !state.Orthographic}
	model.Camera = view

	model.UnitLight, model.MechLight, err = s.host.graphicsLights.captureNamed()
	if err != nil {
		return err
	}
	if s.spec.Show == 0 {
		model.Light, err = s.host.graphicsLights.entityTree.CaptureCurrentLight(s.host.graphicsLights.entityLight)
		if err != nil {
			return err
		}
	}
	frame, ok := s.renderer.(presentation.PrivateSceneTargetFrameRenderer)
	if !ok {
		return &nap.UnsupportedCurrent{Operation: "private target actual frame/accumulator receiver is unbound"}
	}
	return frame.WithPrivateSceneTargetFrame(s.target, func(captured nap.CurrentAlphaAccumulatorReference, captureKnown bool) error {
		if !captureKnown {
			return errors.New("private target frame has no actual installed accumulator capture")
		}
		return s.tree.WithOrdinaryDraw(root, nap.OrdinaryCurrentCullCamera(view), s.updateModel, func(pass *nap.CurrentCullPass) error {

			if !captured.IsNull() {
				if err := captured.BeginEmbedded(s.camera); err != nil {
					return err
				}
			}
			return model.WithDraw(s.tree, root, pass, captured, captureKnown, state, world, func(draw presentation.PrivateSceneDraw) error {
				return s.renderer.DrawPrivateSceneTarget(s.target, draw)
			})
		})
	})
}
