//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

const waterHalfControl = "uniform float source_half_target=0.;\n"

func waterHalfSample(sample string) string {
	return "(source_half_target>0.5 ? " + mapFogProjectedRGB + " : (" + sample + "))"
}

func waterHalfProgram(code string, fw, fh int) (string, error) {
	sample := mapSpatialFogSample(fw, fh)
	if strings.Count(code, sample) != 1 {
		return "", errors.New("HalfTile lost its mapped fog expression")
	}
	code = strings.Replace(code, sample, waterHalfSample(sample), 1)
	code = strings.Replace(code, "shader_type spatial;", "shader_type spatial;\n"+waterHalfControl, 1)
	return currentSourceClipProgram(code)
}

func waterHalfBaseProgram(code, position string) (string, error) {
	base, err := currentSourceClipBaseProgram(code, position)
	if err != nil {
		return "", err
	}
	sample := mapSpatialFogSample(0, 0)
	const header = "shader_type spatial;\n" + waterHalfControl
	if strings.Count(base, header) != 1 || strings.Count(base, waterHalfSample(sample)) != 1 ||
		strings.Count(base, "source_half_target") != 2 {
		return "", errors.New("HalfTile lost its refraction fog selection")
	}
	base = strings.Replace(base, header, "shader_type spatial;", 1)
	return strings.Replace(base, waterHalfSample(sample), sample, 1), nil
}

func waterHalfFog(space currentDrawSpace, src *spatialPart) (*currentProjectedTextureBinding, error) {
	fog := src.mapFogState
	if fog == nil || !src.mapFogBound || src.mapFogMaterial != src.material || src.mapFogFrame != fog.frame || src.mapFogTail != nil {
		return nil, errors.New("Water HalfTile lost the applied map fog")
	}
	frame, err := space.checkedTextureFrame()
	if err != nil {
		return nil, err
	}
	return currentMapTextureBindingInFrame(fog.binding, fog.frame, frame)
}

func publishWaterHalfFog(s *scene, dst *spatialPart, binding *currentProjectedTextureBinding) error {
	s.set(dst.material, "set_shader_parameter", "source_half_target", float64(1))
	return currentMapTextureUniforms(binding, func(name string, v float64) error {
		s.set(dst.material, "set_shader_parameter", name, v)
		return s.err
	})
}

func (l *Land) lowerWaterHalfTiles(packet *currentWaterRolePacket, c currentDrawContext) error {
	selection := packet.selection
	if packet.publication == nil || selection == nil || selection != packet.publication.Refraction || selection.Role != fxcontract.CaptureRefraction || len(packet.halfTiles) != 0 || len(packet.imageRanges) != len(selection.Images) {
		return errors.New("HalfTile requires its single reached refraction range")
	}
	if l.source.TileCount() == 0 {
		return nil
	}
	h, _ := l.source.LightingSource()
	for i := range selection.Images {
		im := &selection.Images[i]
		space, err := waterImageSpace(selection, im)
		if err != nil {
			return err
		}
		c.space = space
		for a := range l.source.TileEntries() {
			if a.Family != terrain.HalfTile {
				continue
			}
			if h == nil || l.units == nil || l.units.fogState == nil || !l.worldMask.Shows(presentation.RenderWorld) {
				return errors.New("Water HalfTile lacks a visible landscape and applied fog")
			}
			t := l.units.tiles[a]
			if t == nil || !t.refractable || t.grid != h {
				return errors.New("Water HalfTile lost the exact live occurrence")
			}
			if t.issue != "" {
				return fmt.Errorf("unavailable Water HalfTile: %s", t.issue)
			}
			if t.shaders == 0 {
				continue
			}
			origin, plot := h.VertexOrigin(a.At)
			src := t.figure.src
			if src.Point != origin || src.PlotSize != plot || src.Scale != 1 || !currentTextureFinite(t.waterRadius) || t.waterRadius < 0 {
				return errors.New("invalid HalfTile placement or extent")
			}

			if !im.Camera.IntersectsSphere([3]float64{float64(origin[0]), float64(origin[1]), float64(origin[2])}, t.waterRadius) {
				continue
			}
			pos := vec3{origin[0] + space.shift.X, origin[2], -origin[1] + space.shift.Z}
			if math.IsInf(float64(pos.X), 0) || math.IsInf(float64(pos.Z), 0) {
				return errors.New("HalfTile placement exceeds target coordinates")
			}
			count := 0
			for j := range t.figure.parts {
				part := &t.figure.parts[j]
				if part.mesh == nil && part.material == nil && part.node == nil {
					continue
				}
				if part.bodyClass != l.source.TerrainBodyClass(2) || part.mapFogState != &l.units.fogState.currentMapTextureMaterial || !part.visible {
					return errors.New("HalfTile class, visibility or fog changed after publication")
				}
				if err = packet.appendWaterGround(c, part, pos, vec3{1, 1, 1}, src.Yaw, true); err != nil {
					return err
				}
				count++
			}
			if err := packet.imageRanges[i].groundOrder.reachHalf(l.source.TerrainBodyClass(2), a.Feature, count); err != nil {
				return err
			}
			if count != t.shaders {
				return errors.New("HalfTile lost a drawable shape")
			}
			packet.imageRanges[i].halfTiles += count
		}
	}
	return nil
}
