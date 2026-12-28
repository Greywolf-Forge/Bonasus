//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/presentation"
	"errors"
	"math"
)

type WorldCameraTarget struct {
	LookType            int32
	LookTypeKnown       bool
	Zoom                *presentation.BattleZoom
	Direction           [3]float32
	Battle              bool
	Point               [3]float32
	PlotSize, MaxTravel float32
}

func (l *Land) CameraTargetXY(plotSize float32) [2]float32 {
	if frame, ok := l.physicalMainFrame(); ok {
		return [2]float32{float32(frame.Target[0]), float32(frame.Target[1])}
	}

	p := l.MapProjection()
	gx, gy := p.MapFromScreen(float32(p.ClientW)/2, float32(p.ClientH)/2)
	return [2]float32{(gx - float32(p.Width)*.5) * plotSize, (float32(p.Height)*.5 - gy) * plotSize}
}

func (l *Land) ScriptView(plotSize float32) presentation.ViewState {
	view := presentation.ViewState{Projection: presentation.ProjectionMap, HasTarget: true, TargetXY: l.CameraTargetXY(plotSize)}
	if frame, ok := l.physicalMainFrame(); ok {

		if !frame.Script.Known || !frame.Current.Zoom.Known {
			return view
		}
		view.HasCamera = true
		view.Look, view.Zoom = frame.Current.Look, frame.Current.Zoom.Value
		view.BaseTurn, view.BasePitch = frame.Script.DesiredBaseTurn, frame.Script.DesiredBasePitch
		view.GlobePhase, view.CanToggleGlobe = frame.Script.GlobePhase, frame.Script.CanToggleGlobe
		return view
	}
	if l.ordinaryZoom != nil && l.mapped != nil && l.mapped.frame != nil {

		view.TargetXY = [2]float32{float32(l.mapped.frame.Target[0]), float32(l.mapped.frame.Target[1])}
		view.HasCamera = true
		view.Look = l.mapped.frame.Current.Look
		view.CanToggleGlobe, view.GlobePhase = l.ordinaryZoom.GlobeDetail(*l.mapped.frame)
		view.Zoom, view.BaseTurn, view.BasePitch = l.ordinaryZoom.ScriptCameraControls(*l.mapped.frame)
	}
	return view
}

func (l *Land) zoomAroundCenter(scale float32, width, height int) {
	if scale == l.scale {
		return
	}
	cx, cy := float32(width)/2, float32(height)/2
	factor := scale / l.scale
	l.x, l.y = cx+(l.x-cx)*factor, cy+(l.y-cy)*factor
	l.scale = scale
}

func (l *Land) ConfigureZoom(source presentation.OrdinaryLens, m presentation.CameraMap) error {
	w, h := l.viewport[0], l.viewport[1]
	if frame, ok := l.physicalMainFrame(); ok {
		if frame.Width != w || frame.Height != h {
			return errors.New("physical Main resize requires its actual SDK viewport producer")
		}
		return nil
	}
	if l.mapped != nil && l.units == nil {
		if e := l.unitViewport(w, h); e != nil {
			return e
		}
	}
	r, err := source.Range(m, w, h)
	if err != nil {
		return err
	}
	if l.ordinaryZoom != nil {
		l.ordinaryZoom.Reframe(r)
		if l.battleOrigin != nil {
			l.battleScale = l.ordinaryZoom.Scale()
			return nil
		}
		if l.aim != nil && l.aimScale > 0 {
			l.aimScale = l.ordinaryZoom.Scale()
			return nil
		}
		if l.scale == l.ordinaryZoom.Scale() {
			if l.mapped != nil && l.mapped.frame == nil {
				return l.updateUnitCamera()
			}
			return nil
		}
	} else {
		z := r.Start(source.Start)
		l.ordinaryZoom = &z
	}
	l.zoomAroundCenter(l.ordinaryZoom.Scale(), w, h)
	s := scene{w: l.window}
	s.set(l.root, "set_scale", vec2{l.scale, l.scale})
	s.set(l.root, "set_position", vec2{l.x, l.y})
	if s.err != nil {
		return s.err
	}
	return l.updateUnitCamera()
}

func (l *Land) ResizeViewport(width, height int, source presentation.OrdinaryLens, m presentation.CameraMap) error {
	if e := l.window.check(); e != nil {
		return e
	}
	if l.capture != nil {
		return errors.New("display mode requires the mapped world")
	}
	if l.viewport == [2]int{width, height} {
		return nil
	}
	r, e := source.Range(m, width, height)
	if e != nil {
		return e
	}
	oldW, oldH := l.viewport[0], l.viewport[1]
	ratio := float32(math.Hypot(float64(width), float64(height)) / math.Hypot(float64(oldW), float64(oldH)))
	l.x += float32(width-oldW) * .5
	l.y += float32(height-oldH) * .5
	l.viewport = [2]int{width, height}
	l.aimScale *= ratio
	l.battleScale *= ratio
	scale := l.scale * ratio
	if l.ordinaryZoom != nil {
		l.ordinaryZoom.Reframe(r)
		if l.battleOrigin == nil && (l.aim == nil || l.aimScale <= 0) {
			scale = l.ordinaryZoom.Scale()
		}
	}
	l.zoomAroundCenter(scale, width, height)
	s := scene{w: l.window}
	s.set(l.root, "set_scale", vec2{l.scale, l.scale})
	s.set(l.root, "set_position", vec2{l.x, l.y})
	if u := l.units; u != nil {
		u.width, u.height = width, height
		s.set(u.container, "set_size", vec2{float32(width), float32(height)})
	}
	if s.err != nil {
		return s.err
	}
	return l.updateUnitCamera()
}

func (l *Land) SetCameraZoom(zoom float32) {
	if l.battleOrigin == nil && l.ordinaryZoom != nil {
		l.ordinaryZoom.SetZoom(zoom)
	}
}

func (l *Land) PhysicalMainIncarnation() (uint32, bool) {
	if l == nil {
		return 0, false
	}
	_, physical := l.physicalMainFrame()
	return l.unitFrameIncarnation, physical && l.unitFrameIncarnation != 0
}

func (l *Land) WheelZoom(out bool) {
	if l.battleOrigin != nil || l.ordinaryZoom == nil {
		return
	}
	l.ordinaryZoom.Wheel(out)
}

func (l *Land) ApplyCameraRequest(incarnation uint32, serial uint64, target *WorldCameraTarget) (bool, error) {
	if l == nil || incarnation == 0 || l.unitFrameIncarnation != incarnation || serial == 0 {
		return false, errors.New("camera request has no matching live WORLD owner")
	}
	if serial <= l.cameraRequestSerial {
		return false, nil
	}
	if serial != l.cameraRequestSerial+1 {
		return false, errors.New("camera source request order skipped an unapplied call")
	}
	if err := l.Aim(target); err != nil {
		return false, err
	}
	l.cameraRequestSerial = serial
	return true, nil
}

func (l *Land) Aim(target *WorldCameraTarget) error {
	if l == nil || l.ordinaryZoom == nil {
		return errors.New("camera look requires the existing constructed ordinary owner")
	}
	if target != nil {
		if admitted, err := l.ordinaryZoom.CameraLookAdmitted(); err != nil || !admitted {
			return err
		}
		if !target.LookTypeKnown {
			return errors.New("camera look lacks the actual source look argument")
		}
		if !(target.PlotSize > 0) || math.IsInf(float64(target.PlotSize), 0) || target.MaxTravel < 0 || math.IsNaN(float64(target.MaxTravel)) || math.IsInf(float64(target.MaxTravel), 0) {
			return errors.New("camera look has invalid detached target operands")
		}
		for _, value := range target.Point {
			if math.IsNaN(float64(value)) || math.IsInf(float64(value), 0) {
				return errors.New("camera look has a nonfinite detached point")
			}
		}
		battle := target.LookType == presentation.CameraLookBattle || target.LookType == presentation.CameraLookBattleZoom
		if target.Battle != battle || (target.Zoom != nil) != (target.LookType == presentation.CameraLookBattleZoom) {
			return errors.New("camera look disagrees with its source battle operands")
		}
	}
	var change presentation.CameraLookChange
	var err error
	if target == nil {
		change, err = l.ordinaryZoom.RestoreCameraLook()
	} else {
		change, err = l.ordinaryZoom.SelectCameraLook(target.LookType)
	}
	if err != nil || !change.Accepted {
		return err
	}

	l.setCameraAim(target)
	if change.CopyCurrent || change.Immediate {
		l.advanceAim(0, l.viewport[0], l.viewport[1])
		l.cameraTransformDirty = true
	}
	return nil
}

func (l *Land) setCameraAim(target *WorldCameraTarget) {
	wasLocked := l.battleOrigin != nil

	l.offensiveLens = target != nil && target.Battle && target.Zoom != nil
	if l.aim == nil {
		l.aimScale = 0
	}
	l.aimBearing = 0
	if wasLocked {
		l.aimScale = l.battleScale
		l.aimBearing = l.battleBearing
	}
	if target != nil && (target.Battle || target.LookTypeKnown && target.LookType >= presentation.CameraLookCity && target.LookType <= presentation.CameraLookShrine) {
		if l.battleOrigin == nil {
			l.battleScale = l.aimScale
			if l.battleScale <= 0 {
				l.battleScale = l.scale
			}
			l.battleBearing = l.aimBearing
			l.battleOrigin = l.aim
			if l.battleOrigin == nil {
				point := l.CameraTargetXY(target.PlotSize)
				l.battleOrigin = &WorldCameraTarget{Point: [3]float32{point[0], point[1], l.targetZ}, PlotSize: target.PlotSize, MaxTravel: target.MaxTravel}
			}
		}
		if target.Zoom != nil {
			l.aimBearing = presentation.BattleHeading(target.Direction, l.battleBearing, 0)
		}
	} else if l.battleOrigin != nil {
		if target == nil {
			target = l.battleOrigin
		}
		l.battleOrigin = nil
		l.battleScale = 0
		l.battleBearing = 0
	}
	l.aim = target
}

func (l *Land) interruptAim(width, height int) {
	if l.aim != nil && l.battleOrigin == nil && (l.bearing != l.aimBearing || l.aimScale > 0 && l.aimScale != l.scale) {
		cx, cy := float32(width)/2, float32(height)/2
		x, y := l.mapFromScreen(cx, cy)
		l.bearing = l.aimBearing
		if l.aimScale > 0 {
			l.scale = l.aimScale
		}
		x, y = presentation.RotateMapPoint(x, y, l.bearing)
		l.x, l.y = cx-x*l.scale, cy-y*l.scale
	}
	l.aim = nil
}
func (l *Land) advanceAim(seconds float64, width, height int) bool {
	if l.aim == nil {
		return false
	}
	v := l.aim
	targetScale := l.aimScale
	if targetScale <= 0 {
		targetScale = l.scale
	}
	centerY := float32(.5)
	if v.Zoom != nil {
		targetScale, centerY = v.Zoom.PlanarLens(width, height, v.PlotSize)
		if l.mapped != nil {
			centerY = .5
		}
	}
	wx, wy := float32(l.report.Width)/2+v.Point[0]/v.PlotSize, float32(l.report.Height)/2-v.Point[1]/v.PlotSize
	cx, cy := float32(width)/2, float32(height)*centerY
	projectX, projectY := presentation.RotateMapPoint(wx, wy, l.aimBearing)
	goalX, goalY := cx-projectX*targetScale, cy-projectY*targetScale
	currentX, currentY := presentation.RotateMapPoint(wx, wy, l.bearing)
	dx, dy, ds := goalX-l.x, goalY-l.y, targetScale-l.scale

	d := float32(math.Hypot(float64(cx-currentX*l.scale-l.x), float64(cy-currentY*l.scale-l.y))) * v.PlotSize / l.scale
	dz := v.Point[2] - l.targetZ
	d = float32(math.Hypot(float64(d), float64(dz)))
	da := l.aimBearing - l.bearing

	if seconds <= 0 || (d < 0.1 && math.Abs(float64(ds)) < 1e-4 && math.Abs(float64(da)) < 1e-5) || d > v.MaxTravel {
		l.x, l.y, l.scale, l.bearing, l.targetZ = goalX, goalY, targetScale, l.aimBearing, v.Point[2]
		l.aim = nil
	} else {
		f := min(float32(seconds*5), 0.3)

		l.targetZ = float32(l.targetZ*(1-f)) + float32(v.Point[2]*f)
		if da == 0 {
			l.x += f * dx
			l.y += f * dy
			l.scale += f * ds
		} else {

			oldX, oldY := presentation.RotateMapPoint((cx-l.x)/l.scale, (cy-l.y)/l.scale, -l.bearing)
			l.bearing += f * da
			l.scale += f * ds
			rx, ry := presentation.RotateMapPoint(oldX+f*(wx-oldX), oldY+f*(wy-oldY), l.bearing)
			l.x, l.y = cx-rx*l.scale, cy-ry*l.scale
		}

		if goalX-l.x == dx && goalY-l.y == dy && targetScale-l.scale == ds && l.aimBearing-l.bearing == da && v.Point[2]-l.targetZ == dz {
			l.x, l.y, l.scale, l.bearing, l.targetZ = goalX, goalY, targetScale, l.aimBearing, v.Point[2]
			l.aim = nil
		}
	}
	return true
}
