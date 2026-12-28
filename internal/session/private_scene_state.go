//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type PrivateSceneState struct {
	Phase                                string
	Constructed, Terminal, Detached      bool
	Width, Height                        int32
	Elapsed, Yaw, Elevation, Distance    float32
	Target                               [3]float32
	Delay, Speed, Rate, Angle            float32
	Descending, Redraw, Hovered, Touched bool
	LeftDown, MiddleDown, RightDown      bool
	Palette                              int32
	GraphicsLevel                        int32
	GraphicsLevelKnown                   bool
	SceneObject, ArtObject               int
	Camera                               nap.CurrentCameraState
	CameraWorld                          lsystem.DefinitionTransform
	ActorCurrent, ActorDesired           uint16
	ActorTime                            float32
	LoadedSequences                      int
	HasActor                             bool
}

func (s *PrivateScene) State() (PrivateSceneState, error) {
	var out PrivateSceneState
	if err := s.check(); err != nil {
		return out, err
	}
	out = PrivateSceneState{Phase: s.phase, Constructed: s.constructed, Terminal: s.terminal, Detached: s.detached,
		Width: s.spec.Width, Height: s.spec.Height, Elapsed: s.elapsed, Yaw: s.yaw, Elevation: s.elevation, Distance: s.distance,
		Target: [3]float32{s.targetX, s.targetY, s.targetZ}, Delay: s.delay, Speed: s.speed, Rate: s.rate, Angle: s.angle,
		Descending: s.descending, Redraw: s.redraw, Hovered: s.hovered, Touched: s.touched,
		LeftDown: s.leftDown, MiddleDown: s.middleDown, RightDown: s.rightDown}
	if s.palette != nil {
		out.Palette = s.palette.palette
	}
	if s.host.graphicsLevel != nil {
		out.GraphicsLevel = *s.host.graphicsLevel
		out.GraphicsLevelKnown = true
	}
	if s.terminal {
		return out, nil
	}
	var err error
	out.SceneObject, out.ArtObject = -1, -1
	if !s.root.Borrow().IsNull() {
		out.SceneObject, err = s.sceneRoot()
		if err != nil {
			return out, err
		}
	}
	if !s.art.Borrow().IsNull() {
		out.ArtObject, err = s.artRoot()
		if err != nil {
			return out, err
		}
	}
	if s.camera != nil {
		out.Camera, err = s.camera.State()
		if err != nil {
			return out, err
		}
		out.CameraWorld, err = s.camera.World()
		if err != nil {
			return out, err
		}
	}
	if actor := s.actor.Borrow(); actor != nil {
		state := actor.State()
		out.ActorCurrent = state.Current
		out.ActorDesired = state.Desired
		out.ActorTime = state.Time
		out.LoadedSequences = len(state.LoadedOrder)
		out.HasActor = true
	}
	return out, nil
}
