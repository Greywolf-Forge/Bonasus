//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

type modelMotion struct {
	play     *nap.InlinePlayback
	poseTime float32
	clock    nap.InlineTimeCache
	layers   []sceneLayerUV
}

func (l *Land) startTilePose(t *tileFigure, channels *nap.InlineRig, a terrain.TileInstance) error {
	m := &modelMotion{play: channels.Instance()}
	f := &t.figure
	f.mesh = m.play.Pose
	if err := f.mesh.PlaceAtOrigin(1); err != nil {
		return err
	}
	if err := l.bindModelPose(f, a.Family == terrain.PlotTile); err != nil {
		return err
	}

	if a.Model.Animated {
		t.motion = m
		if err := m.play.Sample(0, &m.clock); err != nil {
			return err
		}
	}
	return m.play.Apply()
}

func (l *Land) bindModelPose(f *spatialFigure, lit bool) error {
	if f.mesh.HasSoftwareSkin() {
		pool, err := l.window.SharedGeometryResidency()
		if err != nil {
			return err
		}
		projection, err := pool.SkinCPUProjection()
		if err != nil {
			return err
		}
		if err := f.mesh.EnableSoftwareSkin(projection, f.src.Scale); err != nil {
			return err
		}
	} else if lit {
		f.mesh.EnableRigidNormals(f.src.Scale)
	}
	return l.bindFigureCamera(f)
}

func (l *Land) advanceTilePose(t *tileFigure, delta float32) error {
	return l.advanceModelPose(&t.figure, t.motion, delta)
}

func (l *Land) advanceModelPose(f *spatialFigure, m *modelMotion, delta float32) error {
	if err := l.bindFigureCamera(f); err != nil {
		return err
	}

	next := m.poseTime + delta
	if !(delta >= 0 && next <= math.MaxFloat32) {
		return fmt.Errorf("invalid model pose time at %g + %g", m.poseTime, delta)
	}
	if err := m.play.Sample(next, &m.clock); err != nil {
		return err
	}
	m.poseTime = next
	if err := m.play.Apply(); err != nil {
		return err
	}
	for i := range f.parts {
		part := &f.parts[i]
		sh := &f.mesh.Shapes[i]
		if part.mesh == nil {
			continue
		}
		s := scene{w: l.window}
		if part.currentLight != nil && sh.Material != nil && f.mesh.SceneSkin(i) == nil {
			part.publishMaterialColors(&s, sh.Material, true)
			if s.err != nil {
				return s.err
			}
		}
		if part.mapping != nil && part.mapping.retained {
			if err := reachTileTransform(sh, part.mapping.slot); err != nil {
				return err
			}
		}
	}
	s := scene{w: l.window}
	for i := range m.layers {
		r := &m.layers[i]
		if err := r.update(&s, &f.parts[r.part], &f.mesh.Shapes[r.part]); err != nil {
			return err
		}
	}
	if s.err != nil {
		return s.err
	}
	return l.updateSpatialParts(f)
}

func reachTileTransform(sh *nap.RestShape, slot int) error {
	if !hasSpatialMap(sh, slot) {
		return fmt.Errorf("tile lost texture map %d", slot)
	}
	m := &sh.Texturing.Textures[slot]
	if !m.HasTransform {
		return nil
	}
	_, err := m.Transform.GetCurrentTextureMatrix()
	return err
}

func tileDiffuseShader(sh *nap.RestShape, p *spatialPart, colors spatialColorSource) (string, int, error) {
	if len(sh.Data.VertexColors) != len(sh.Positions) {
		return "", 0, fmt.Errorf("tile COLOR0 length %d does not match %d vertices", len(sh.Data.VertexColors), len(sh.Positions))
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", 0, err
	}
	if err = reachTileTransform(sh, 0); err != nil {
		return "", 0, err
	}
	var reader *currentRigidSurfaceReader
	if colors == spatialCurrentPrimary {
		reader = &currentRigidSurfaceReader{slot: 0, retainedUV: true}
	}
	code, slot, err := currentRigidSurfaceShader(sh, raster, colors, reader)
	if err != nil {
		return "", 0, err
	}
	p.mapping = &spatialUV{slot: slot, retained: true}
	p.colors = make([][4]byte, len(sh.Positions))
	for j, c := range sh.Data.VertexColors {
		p.colors[j] = packedCityColor(c)
	}
	return code, slot, nil
}

func (l *Land) tileShapeShader(a terrain.TileInstance, sh *nap.RestShape, p *spatialPart, fw, fh int, contoured bool) (string, int, error) {

	if a.Family == terrain.PlotTile {
		return l.featureSunShader(sceneSunView(sh), p)
	}
	raw := a.Family == terrain.HalfTile && sh.Raster.Vertex != nil && sh.Raster.Vertex.Vertex == 2
	var code string
	var slot int
	var err error
	if raw {
		code, slot, err = tileDiffuseShader(sh, p, spatialCurrentUnlitVertex)
	} else {
		code, slot, err = tileBodyShader(sh)
	}
	if err != nil {
		return "", 0, err
	}
	if !a.Model.Animated {
		opacity := float32(1)
		if sh.Material != nil {
			opacity = sh.Material.Alpha
		}
		code = strings.Replace(code, "uniform float opacity=1.;", "const float opacity=float("+shaderFloat(opacity)+");", 1)
	}
	return mapSpatialShader(code, fw, fh, contoured, raw), slot, nil
}
