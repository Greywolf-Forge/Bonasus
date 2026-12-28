//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"math"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

type MapPointObservation struct {
	Plot       [2]int
	Admitted   bool
	Client     *[2]int
	Extent     [2]int
	RoundTrip  [2]int
	WorldPoint [3]float32
	NativeXY   [2]float32
	Depth      float64
	Frame      *presentation.WorldFrame
	Error      string

	Incarnation           uint32
	AimPending            bool
	ZoomPending           bool
	MainRequestSerial     uint64
	CurrentMatchesApplied bool

	RootExtent       *RootExtent
	ProjectionExtent [2]int
	UnitExtent       [2]int
}

func (l *Land) ObserveMapPoint(plot [2]int) (out MapPointObservation, err error) {
	out.Plot, out.RoundTrip = plot, [2]int{-1, -1}
	defer func() {
		if err != nil {
			out.Error = err.Error()
		}
	}()
	if l == nil || l.root == nil || l.window == nil || l.units == nil || l.units.camera == nil || l.capture != nil {
		out.Error = "map point requires the active mapped Land"
		return
	}
	if err = l.window.check(); err != nil {
		return
	}
	if l.window.mappedLand != l {
		out.Error = "map point Land is not the installed WORLD"
		return
	}
	if _, physical := l.physicalMainFrame(); physical {
		out.Error = "map point source Main diagnostic lacks its SDK pending-state observation"
		return
	}
	progress, err := l.window.DrawProgress()
	if err != nil {
		return
	}
	if progress.Completed == 0 || progress.Begun != progress.Completed {
		out.Error = "map point requires a completed native Step"
		return
	}
	projection := l.MapProjection()
	relief, ok := projection.Landscape.(*terrain.Relief)
	if !ok || relief == nil || projection.Perspective == nil {
		out.Error = "map point lacks the applied perspective or landscape"
		return
	}
	frame := *projection.Perspective
	out.Frame = &frame
	out.Incarnation = l.unitFrameIncarnation
	out.AimPending = l.aim != nil
	out.MainRequestSerial = l.cameraRequestSerial
	current, _, err := l.NextUnitFrameCamera()
	if err != nil {
		return
	}
	out.ZoomPending = l.ordinaryZoom.ZoomPending()
	out.CurrentMatchesApplied = current == frame
	grid, size := relief.PlotGrid(), relief.PlotSize()
	if grid.X != projection.Width || grid.Y != projection.Height || !(size > 0) ||
		math.IsInf(float64(size), 0) || plot[0] < 0 || plot[1] < 0 || plot[0] >= grid.X || plot[1] >= grid.Y {
		out.Error = "map point is outside its actual landscape"
		return
	}
	extent, err := l.window.ObserveExtent(l)
	if err != nil {
		return
	}
	out.Extent = extent.Texture
	out.RootExtent = &extent
	out.ProjectionExtent = [2]int{projection.ClientW, projection.ClientH}
	out.UnitExtent = [2]int{l.units.width, l.units.height}
	if !extent.ClientProjectionMatches(frame.Width, frame.Height, true) ||
		[2]int{projection.ClientW, projection.ClientH} != out.Extent ||
		[2]int{l.units.width, l.units.height} != out.Extent {
		out.Error = "map point camera, viewport and native client extents disagree"
		return
	}

	mapWidth, mapHeight := float32(grid.X)*size, float32(grid.Y)*size
	point := [3]float32{
		(float32(plot[0])*mapWidth)/float32(grid.X) - mapWidth/2 + size/2,
		(float32(plot[1])*mapHeight)/float32(grid.Y) - mapHeight/2 + size/2,
		0,
	}
	point[2], err = relief.HeightAt(point, true)
	if err != nil {
		return
	}
	point, err = relief.NearestImage(point, [3]float32{float32(frame.Target[0]), float32(frame.Target[1]), float32(frame.Target[2])})
	if err != nil {
		return
	}
	out.WorldPoint = point
	cpuX, cpuY, depth := frame.Project([3]float64{float64(point[0]), float64(point[1]), float64(point[2])})
	if math.IsNaN(depth) || math.IsInf(depth, 0) {
		out.Error = "map point has nonfinite applied-camera depth"
		return
	}
	out.Depth = depth

	nativePoint := vec3{
		float32(float64(grid.X)*.5 + float64(point[0])/float64(size)),
		float32(float64(point[2]) / float64(size)),
		float32(float64(grid.Y)*.5 - float64(point[1])/float64(size)),
	}
	s := scene{w: l.window}
	inside := s.integer(l.units.camera, "is_inside_tree") != 0
	behind := s.integer(l.units.camera, "is_position_behind", nativePoint) != 0
	if err = s.err; err != nil {
		return
	}
	if !inside || behind || !(depth >= frame.Near && depth <= frame.Far) {
		out.Error = "map point is behind or outside the applied camera depth"
		return
	}
	native, err := l.window.cameraProjectPoint(l.units.camera, nativePoint)
	if err != nil {
		return
	}
	for _, value := range []float64{cpuX, cpuY, float64(native.X), float64(native.Y)} {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			out.Error = "map point has nonfinite client projection"
			return
		}
	}
	out.NativeXY = [2]float32{native.X, native.Y}
	if native.X < 0 || native.Y < 0 || float64(native.X) >= float64(out.Extent[0]) || float64(native.Y) >= float64(out.Extent[1]) ||
		cpuX < 0 || cpuY < 0 || cpuX >= float64(out.Extent[0]) || cpuY >= float64(out.Extent[1]) {
		out.Error = "map point is outside the native or applied client"
		return
	}
	x, y := math.Round(float64(native.X)), math.Round(float64(native.Y))
	if x < 0 || y < 0 || x >= float64(out.Extent[0]) || y >= float64(out.Extent[1]) {
		out.Error = "map point is outside the native client"
		return
	}

	if math.Round(cpuX) != x || math.Round(cpuY) != y {
		out.Error = "native camera and applied frame disagree at the client pixel"
		return
	}
	_, _, px, py, hit := projection.GridAt(float32(x), float32(y))
	out.RoundTrip = [2]int{px, py}
	if !hit || out.RoundTrip != plot {
		out.Error = "map point roundtrip does not reach the requested plot"
		return
	}
	out.Client, out.Admitted = &[2]int{int(x), int(y)}, true
	return
}
