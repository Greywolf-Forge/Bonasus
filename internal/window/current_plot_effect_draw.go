//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/silvestris"
	"bonasusx5/internal/terrain"
)

type PlotEffectObjectReport struct {
	DrawEye   [3]float64
	MapShift  vec3
	Object    uint32
	Import    int
	Source    string
	Particle  bool
	Triangles int
	Textures  []SceneTexture
}

type PlotEffectDrawReport struct {
	FrameOrdinal, NativeDrawBegun uint64
	BaseEye                       [3]float64
	PlotSize                      float32
	Owner                         uint64
	Role                          string
	Objects                       []uint32
	Draws                         []PlotEffectObjectReport
	Shapes, Triangles             int
	Textures                      []SceneTexture
	Partial                       []string `json:",omitempty"`
}

func (l *Land) currentPlotEffectCamera(plotSize float32) (presentation.WorldFrame, error) {
	if plotSize <= 0 || math.IsNaN(float64(plotSize)) || math.IsInf(float64(plotSize), 0) {
		return presentation.WorldFrame{}, errors.New("Plot effect camera requires its positive PlotSize")
	}
	projection := l.MapProjection()
	eye := projection.CameraEye(plotSize)
	if l.capture != nil {
		mapped := l.unitCameraEye()
		eye = [3]float32{(mapped.X - float32(l.report.Width)*.5) * plotSize,
			(float32(l.report.Height)*.5 - mapped.Z) * plotSize, mapped.Y * plotSize}
	}
	forward, up, right := projection.CameraAxes()
	var camera presentation.WorldFrame
	if f := projection.Perspective; f != nil {
		camera.Left, camera.RightEdge, camera.Bottom, camera.Top = f.Left, f.RightEdge, f.Bottom, f.Top
		camera.Near, camera.Far, camera.Orthographic = f.Near, f.Far, f.Orthographic
	}
	for i := range 3 {
		camera.Eye[i] = float64(eye[i])
		camera.Forward[i], camera.Up[i], camera.Right[i] = float64(forward[i]), float64(up[i]), float64(right[i])
	}
	return camera, nil
}

func (l *Land) publishCurrentPlotEffects(n *plotNodes, drawable bool) (err error) {
	if n == nil || n.current == nil || n.current.parent == nil || n.current.parentExecution == nil || n.current.released {
		return errors.New("Plot effect draw has no retained live layout")
	}
	c := n.current
	if !drawable && c.effects.current == nil {
		return nil
	}
	if c.effects.current == nil {
		c.effects.current = &currentUnitFigure{}
	}
	pass, err := l.beginRetainedFigure(&c.effects, 0, UnitFigureReport{})
	if err != nil {
		return err
	}
	if n.host != nil {
		pass.unitLight, pass.mechLight = n.host.UnitLight, n.host.MechLight
	}
	pass.plotScene = c
	pass.prepareTexture = func(view nap.CurrentView, object, slot int) error {
		return c.parentExecution.PrepareDrawTexture(c.parent, view, object, slot)
	}

	firstVisible := c.effectReport.FrameOrdinal == 0 || c.effectReport.Shapes == 0
	c.report = c.report[:0]
	c.effectReport = PlotEffectDrawReport{Owner: c.publicationKey.serial, Role: "Parent",
		FrameOrdinal: c.drawFrameOrdinal, NativeDrawBegun: l.window.drawFrame.Begun,
		BaseEye: l.plotFrameCamera.Eye, PlotSize: n.plotSize}
	defer func() {
		if silvestris.X2() {
			if e := l.window.hideFigureTail(&pass); e != nil {
				err = errors.Join(err, e)
			}
		}
		report := l.endCurrentFigure(&pass, true)
		c.effectReport.Shapes, c.effectReport.Triangles = report.Shapes, report.Triangles
		c.effectReport.Textures = slices.Clone(report.Textures)
		c.effectReport.Partial = slices.Clone(report.Partial)
		c.report = append(c.report, report.Particles...)
		for _, geometry := range c.effects.current.geometry[:pass.reached] {
			c.effectReport.Objects = append(c.effectReport.Objects, geometry.object)
		}
		tracePlotImageSubmission(c.effectReport, l.report.Width, l.unitFrameIncarnation, firstVisible)
	}()
	if !drawable {
		return nil
	}
	if l.units == nil {
		return errors.New("visible Plot has no live map publication owner")
	}

	pass.plotFog = l.mapFogState
	if pass.plotFog == nil || pass.plotFog.source != mapFogSourceOf(l.source) {
		pass.plotFog, err = l.prepareMapFog(l.source)
		if err != nil {
			return err
		}
	}

	drawCamera := func(camera presentation.WorldFrame, shift vec3) error {
		var eye nap.NIFVec3
		eye.X, eye.Y, eye.Z = float32(camera.Eye[0]), float32(camera.Eye[1]), float32(camera.Eye[2])
		var basis nap.NIFMatrix3Raw
		for column, vector := range [3][3]float64{camera.Forward, camera.Up, camera.Right} {
			for row := range 3 {
				basis[3*row+column] = float32(vector[row])
			}
		}
		tree := c.parent
		err = tree.VisitCurrentPlotDrawObjects(tree.Root(), c.ordinaryViews, func(item nap.CurrentDrawObject) error {
			if item.View.Space != -1 {
				return errors.New("Plot shared draw lost its absolute CURRENT view")
			}
			shapes, triangles, textures := pass.report.Shapes, pass.report.Triangles, len(pass.report.Textures)
			row, contour, drawErr := c.parentExecution.CapturePlotContourDraw(c.source.Parent, tree, item, eye, basis)
			if drawErr == nil {
				if item.LegacyParticle && !contour {
					var particles *nap.CurrentLegacyParticleDrawObservation
					if particles, drawErr = c.parentExecution.CapturePlotLegacyParticleDraw(c.source.Parent, tree, item); drawErr == nil {
						var hideErr error
						drawErr, hideErr = l.appendCurrentLegacyParticlePacketRow(&pass, particles, int32(n.parentClass), camera, shift, n.plotSize)
						drawErr = errors.Join(drawErr, hideErr)
					}
				} else if contour && row.SkinCPU() != nil {
					context := l.currentDrawContext(n.plotSize, shift)
					context.deferAlpha, context.plotFog = pass.deferAlpha, pass.plotFog
					pass.mapCamera = camera
					drawErr = context.appendPlotDefaultSkin(&pass, row.SkinCPU(), int32(n.parentClass))
				} else if contour {
					var hideErr error
					drawErr, hideErr = l.appendCurrentRigidPacketRow(&pass, row.Rigid(), int32(n.parentClass), shift, n.plotSize)
					drawErr = errors.Join(drawErr, hideErr)
				} else {
					drawErr = l.appendCurrentOrdinaryDrawObject(&pass, tree, item, int32(n.parentClass), camera, shift, n.plotSize)
				}
			}
			if drawErr = l.window.isolateRefusedShape(item, drawErr); drawErr != nil {
				return fmt.Errorf("Plot Parent shared object=%d source=%q particle=%t: %w", item.Object, item.Source, item.Particle, drawErr)
			}
			if pass.report.Shapes != shapes {
				c.effectReport.Draws = append(c.effectReport.Draws, PlotEffectObjectReport{Object: uint32(item.Object), DrawEye: camera.Eye, MapShift: shift,
					Import: item.View.Import, Source: item.Source, Particle: item.Particle,
					Triangles: pass.report.Triangles - triangles, Textures: slices.Clone(pass.report.Textures[textures:])})
			}
			return nil
		})
		return err
	}
	if l.plotPublications != nil && l.plotPublications.poseDomain == PlotPoseSource && l.plotFrameOrdinal != 0 {
		if n.sourceDrawOrdinal != l.plotFrameOrdinal {
			return errors.New("Plot source draw lost its retained actual occurrences")
		}
		for _, draw := range n.sourceDraws {
			if draw.part != terrain.PlotParentEntityBody || !draw.visible {
				continue
			}
			shift := cameraImageShift(l.plotFrameCamera, draw.view, float64(n.plotSize))
			if err = drawCamera(draw.view, shift); err != nil {
				break
			}
		}
	} else {
		var camera presentation.WorldFrame
		camera, err = l.currentPlotEffectCamera(n.plotSize)
		if err == nil {
			err = drawCamera(camera, vec3{})
		}
	}
	if err != nil {
		pass.report.Partial = append(pass.report.Partial, err.Error())
	}
	return err
}

var traceAllPlotImages = os.Getenv("X5_TRACE_PLOT_IMAGES") == "all"
var tracePlotImages = traceAllPlotImages || os.Getenv("X5_TRACE_PLOT_IMAGES") == "1"

func tracePlotImageSubmission(report PlotEffectDrawReport, width int, incarnation uint32, firstVisible bool) {
	if !tracePlotImages || width <= 0 || report.FrameOrdinal == 0 || report.NativeDrawBegun == 0 ||
		report.Shapes == 0 || report.Triangles == 0 || len(report.Partial) != 0 {
		return
	}
	for _, draw := range report.Draws {
		if draw.Triangles <= 0 || !firstVisible && math.Abs(float64(draw.MapShift.X)) < float64(width)-.01 {
			continue
		}
		raw, err := json.Marshal(struct {
			Incarnation                          uint32
			Owner, FrameOrdinal, NativeDrawBegun uint64
			MapWidth                             int
			PlotSize                             float32
			BaseEye, DrawEye                     [3]float64
			MapShift                             vec3
			Object                               uint32
			Source                               string
			Shapes, Triangles                    int
		}{incarnation, report.Owner, report.FrameOrdinal, report.NativeDrawBegun, width,
			report.PlotSize, report.BaseEye, draw.DrawEye, draw.MapShift,
			draw.Object, draw.Source, report.Shapes, draw.Triangles})
		if err == nil {
			fmt.Fprintln(os.Stderr, "Plot image submitted", string(raw))
		}
		if !traceAllPlotImages || !firstVisible {
			return
		}
	}
}

type PlotNativeDrawObject struct {
	Object    uint32
	Source    string
	DrawEye   [3]float64
	MapShift  vec3
	Triangles int
}

type PlotNativeDraw struct {
	Incarnation                                         uint32
	Owner, FrameOrdinal, NativeDrawBegun, CompletedDraw uint64
	BaseEye                                             [3]float64
	PlotSize                                            float32
	Shapes, Triangles                                   int
	Objects                                             []PlotNativeDrawObject
	Partial                                             []string
}

func (l *Land) ObserveCurrentPlotDraws() ([]PlotNativeDraw, error) {
	if l == nil || l.window == nil {
		return nil, errors.New("Plot native observation lacks its active Land")
	}
	progress, err := l.window.DrawProgress()
	if err != nil {
		return nil, err
	}
	if progress.Completed == 0 || progress.Begun != progress.Completed {
		return nil, nil
	}
	if l.units == nil {
		return nil, nil
	}
	if err := l.flushPlotProjection(); err != nil {
		return nil, err
	}
	var rows []PlotNativeDraw
	for _, id := range l.units.plotOrder {
		n := l.units.plotOwners[id]
		if n == nil || n.current == nil || n.current.released {
			continue
		}
		source := n.current.effectReport
		if source.NativeDrawBegun == 0 || source.Shapes == 0 && len(source.Partial) == 0 {
			continue
		}
		if source.NativeDrawBegun > progress.Completed {
			continue
		}
		row := PlotNativeDraw{Incarnation: l.unitFrameIncarnation,
			Owner: id.serial, FrameOrdinal: source.FrameOrdinal,
			NativeDrawBegun: source.NativeDrawBegun, CompletedDraw: progress.Completed,
			BaseEye: source.BaseEye, PlotSize: source.PlotSize,
			Shapes: source.Shapes, Triangles: source.Triangles, Partial: slices.Clone(source.Partial)}
		for _, draw := range source.Draws {
			row.Objects = append(row.Objects, PlotNativeDrawObject{Object: draw.Object,
				Source: draw.Source, DrawEye: draw.DrawEye, MapShift: draw.MapShift, Triangles: draw.Triangles})
		}
		rows = append(rows, row)
	}
	return rows, nil
}
