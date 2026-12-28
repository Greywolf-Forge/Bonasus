// SPDX-License-Identifier: MIT
package presentation

func (z *OrdinaryZoom) ObserveMainCamera(width, height int32, maximum float32) (WorldFrame, error) {
	m, err := z.mainCameraLive()
	if err != nil {
		return WorldFrame{}, err
	}
	if !m.sourceBirth || !m.initialized || width <= 0 || height <= 0 {
		return WorldFrame{}, mainCameraUnsupported("physical Main observation requires its initialized owner and actual pixel dimensions")
	}
	camera, err := z.AppliedMainCamera()
	if err != nil {
		return WorldFrame{}, err
	}
	state, err := camera.State()
	if err != nil {
		return WorldFrame{}, err
	}
	world, err := camera.World()
	if err != nil {
		return WorldFrame{}, err
	}
	if state.Viewport != [4]float32{0, 1, 1, 0} {
		return WorldFrame{}, mainCameraUnsupported("WorldFrame has no partial-viewport physical camera representation")
	}
	frame := WorldFrame{
		PhysicalMain: true, Orthographic: state.Orthographic,
		Current: WorldCameraCurrent{
			Present: true, Look: z.look.snapshot(),
			Zoom:       CameraZoomCurrent{Known: true, Value: z.current.Zoom},
			SmoothTurn: z.current.SmoothTurn, BaseTurn: z.current.BaseTurn,
		},
		Left: float64(state.Frustum[0]), RightEdge: float64(state.Frustum[1]),
		Top: float64(state.Frustum[2]), Bottom: float64(state.Frustum[3]),
		Near: float64(state.Frustum[4]), Far: float64(state.Frustum[5]),
		MaximumDistance: maximum, Width: int(width), Height: int(height),
	}
	for i := 0; i < 3; i++ {
		frame.Eye[i] = float64(world.Translation[i])
		frame.Forward[i] = float64(world.Rotation[3*i])
		frame.Up[i] = float64(world.Rotation[3*i+1])
		frame.Right[i] = float64(world.Rotation[3*i+2])
		frame.Target[i] = float64(z.current.Target[i])
	}
	distance, err := frame.UnitScaleDistance()
	if err != nil {
		return WorldFrame{}, err
	}
	frame.FocusDistance = float64(distance)
	return frame, nil
}

func (z *OrdinaryZoom) ObserveMainCameraScript(phase GlobePhase, canToggle bool) (WorldCameraScript, error) {
	m, err := z.mainCameraLive()
	if err != nil {
		return WorldCameraScript{}, err
	}
	if !m.sourceBirth || !m.initialized {
		return WorldCameraScript{}, mainCameraUnsupported("script camera observation requires the initialized Main")
	}
	return WorldCameraScript{
		Known: true, DesiredBaseTurn: z.desired.BaseTurn, DesiredBasePitch: z.desired.BasePitch,
		GlobePhase: phase, CanToggleGlobe: canToggle,
	}, nil
}

func (z *OrdinaryZoom) MainCameraCurrentZoom() (float32, error) {
	m, err := z.mainCameraLive()
	if err != nil {
		return 0, err
	}
	if !m.sourceBirth || !m.initialized {
		return 0, mainCameraUnsupported("CURRENT zoom requires the initialized physical Main")
	}
	return z.current.Zoom, nil
}

func (z *OrdinaryZoom) MainCameraCurrentTarget() ([3]float32, error) {
	m, err := z.mainCameraLive()
	if err != nil {
		return [3]float32{}, err
	}
	if !m.sourceBirth {
		return [3]float32{}, mainCameraUnsupported("CURRENT target requires the source-constructed physical Main")
	}
	return z.current.Target, nil
}

func (z *OrdinaryZoom) MainCameraDestination() (int32, [3]float32, error) {
	m, err := z.mainCameraLive()
	if err != nil {
		return 0, [3]float32{}, err
	}
	if !m.sourceBirth {
		return 0, [3]float32{}, mainCameraUnsupported("DESIRED target requires the source-constructed physical Main")
	}
	return z.look.previous, z.desired.Target, nil
}

func (z *OrdinaryZoom) PendingZoomOut() (float32, bool) {
	return z.desired.Zoom, z.desired.Zoom > z.current.Zoom
}
