//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"image"
	"strings"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

const mapFogSamplerDeclaration = "uniform sampler2D map_fog:filter_linear,repeat_enable;\n"

const mapFogProjectionDeclaration = mapFogSamplerDeclaration + mapFogProjectionRows

const mapFogProjectionRows = `
uniform float map_fog_active;
uniform float map_fog_u0; uniform float map_fog_u1;
uniform float map_fog_u2; uniform float map_fog_u3;
uniform float map_fog_v0; uniform float map_fog_v1;
uniform float map_fog_v2; uniform float map_fog_v3;
vec2 projected_map_fog(vec3 position) {
 return vec2(dot(vec4(map_fog_u0,map_fog_u1,map_fog_u2,map_fog_u3),vec4(position,1.)),
             dot(vec4(map_fog_v0,map_fog_v1,map_fog_v2,map_fog_v3),vec4(position,1.)));
}
`

const mapFogProjectedRGB = "(map_fog_active>0.5?texture(map_fog,fog_uv).rgb:vec3(1.))"

const linearMapFog = `
vec3 modulate_map_fog(vec3 rgb, vec3 visibility) {
	if (all(equal(visibility, vec3(1.)))) { return rgb; }
	vec3 y = max(rgb, vec3(0.));
	vec3 display = mix(1.055 * pow(y, vec3(1. / 2.4)) - 0.055,
	                   12.92 * y, lessThanEqual(y, vec3(0.0031308)));
	display *= visibility;
	return mix(pow((display + 0.055) / 1.055, vec3(2.4)),
	           display / 12.92, lessThanEqual(display, vec3(0.04045)));
}
`

func forwardMapFog(code string) string {
	const stage = "ALBEDO=fog*"
	i := strings.Index(code, stage)
	if i < 0 || !strings.Contains(code[:i], "albedo_tex:source_color,") ||
		!strings.Contains(code[:i], "blend_mix") || strings.Contains(code, "display_rgb(") {
		return code
	}
	fragment := strings.Index(code[:i], "void fragment()")
	end := strings.IndexByte(code[i:], ';')
	if fragment < 0 || end < 0 {
		return code
	}
	return editShaderText(code, insertAt(fragment, linearMapFog),
		shaderEdit{at: i, remove: len(stage), text: "ALBEDO=modulate_map_fog("},
		insertAt(i+end, ",fog)"))
}

type mapFogSource struct {
	effect   *nap.CurrentEffectObservation
	size     image.Point
	plotSize float32
	grid     bool
	capture  bool
	reached  bool
}

func mapFogSourceOf(world *terrain.Surface) mapFogSource {
	if world == nil {
		return mapFogSource{}
	}
	source := mapFogSource{effect: world.FogEffect(), capture: world.IsCaptureFog(), reached: true}
	if fog := world.Fog(); fog != nil {
		source.size = fog.Size()
	}
	if grid, _ := world.LightingSource(); grid != nil {
		source.plotSize, source.grid = grid.PlotSize(), true
	}
	return source
}

type currentMapFogState struct {
	currentMapTextureMaterial
	source mapFogSource
}

func (l *Land) prepareMapFog(world *terrain.Surface) (*currentMapFogState, error) {
	return l.prepareMapFogSource(mapFogSourceOf(world))
}

func (l *Land) prepareMapFogSource(from mapFogSource) (*currentMapFogState, error) {
	if err := l.window.check(); err != nil {
		return nil, err
	}
	if !from.reached {
		return nil, errors.New("map fog has no actual Surface")
	}
	effect := from.effect
	if from.capture {
		if old := l.mapFogState; old != nil && old.source.capture {
			return old, nil
		}
		state := &currentMapFogState{currentMapTextureMaterial: currentMapTextureMaterial{effect: effect}, source: from}
		l.mapFogState, l.mapFog = state, nil
		return state, nil
	}
	if effect == nil {
		return nil, &nap.UnsupportedCurrent{Operation: "ordinary map has no published actual TextureEffect"}
	}
	value, err := effect.TextureEffect()
	if err != nil {
		return nil, err
	}
	source, err := currentReachedTextureSource(value)
	if err != nil {
		return nil, err
	}
	var frame currentTexturePositionFrame
	if source != nil {

		if from.grid {
			frame, _ = currentCanonicalMapTextureFrame(from.size, from.plotSize)
		}
	}
	pool, err := l.window.SharedGeometryResidency()
	if err != nil {
		return nil, err
	}
	if old := l.mapFogState; old != nil && !old.source.capture && old.effect == effect && old.frame == frame {
		if old.binding != nil {
			if _, err := pool.currentSourceTextureNative(old.binding.source); err != nil {
				return nil, err
			}
		}
		return old, nil
	}
	prepared, err := pool.prepareCurrentMapTextureMaterial(effect, frame)
	if err != nil {
		return nil, err
	}
	state := &currentMapFogState{currentMapTextureMaterial: *prepared, source: from}
	l.mapFogState, l.mapFog = state, state.native
	return state, nil
}

func (l *Land) bindSpatialMapFog(part *spatialPart, state *currentMapFogState, frame currentTexturePositionFrame) error {
	if state == nil {
		return errors.New("map fog has no reached preparation")
	}
	return l.window.bindCurrentMapTextureMaterial(part, &state.currentMapTextureMaterial, frame)
}

func (l *Land) bindCanonicalMapFog(part *spatialPart, world *terrain.Surface) error {
	state, err := l.prepareMapFog(world)
	if err != nil {
		return err
	}
	return l.bindSpatialMapFog(part, state, state.frame)
}

func (l *Land) bindModelMapFog(part *spatialPart, from mapFogSource, imageShift [3]float32) error {

	if state := l.mapFogState; state != nil && l.window != nil && from.reached &&
		state.source == from && state.effect == from.effect &&
		imageShift == ([3]float32{}) && part != nil && part.currentProgram == nil &&
		part.mesh != nil && part.material != nil && state.pool == l.window.sharedGeometry {
		return l.bindSpatialMapFog(part, state, state.frame)
	}
	state, err := l.prepareMapFogSource(from)
	if err != nil {
		return err
	}
	frame := state.frame
	if state.binding != nil && imageShift != ([3]float32{}) {
		frame, err = currentModelMapTextureFrame(from.size, from.plotSize,
			[12]float32{1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0}, imageShift)
		if err != nil {
			return err
		}
	}
	return l.bindSpatialMapFog(part, state, frame)
}

func (l *Land) bindUnitMapFog(part *spatialPart, imageShift [3]float32) error {
	if l.units == nil || l.units.fogState == nil {
		return &nap.UnsupportedCurrent{Operation: "model map fog lacks its reached publication"}
	}
	return l.bindModelMapFog(part, l.units.fogState.source, imageShift)
}

func (l *Land) rebindMapFogPublication(world *terrain.Surface) error {
	fog, err := l.prepareMapFog(world)
	if err != nil {
		return err
	}
	if l.advanceMapFogPixels(world, fog) {
		return nil
	}

	if l.mapped != nil {
		for _, patch := range l.mapped.chunks {
			if err := l.rebindGroundFog(patch.plotPatch, fog); err != nil {
				return err
			}
		}
	}
	if l.captureWater != nil {
		if err := l.rebindGroundFog(l.captureWater, fog); err != nil {
			return err
		}
	}
	if l.units != nil {
		for _, parts := range [][]spatialPart{l.units.routes.parts, l.units.rivers.parts, l.units.marks.parts, l.units.planes.parts} {
			for i := range parts {
				if parts[i].mapFogBound {
					if err := l.bindSpatialMapFog(&parts[i], fog, fog.frame); err != nil {
						return err
					}
				}
			}
		}
		for _, node := range l.units.culture.nodes {
			for i := range node.figure.parts {
				if err := l.bindSpatialMapFog(&node.figure.parts[i], fog, fog.frame); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (l *Land) retainMapFog(from mapFogSource) *mapFogSource {
	if u := l.units; u != nil && u.fogState != nil && u.fogState.source == from {
		return &u.fogState.source
	}
	independent := from
	return &independent
}

func (l *Land) advanceMapFogPixels(world *terrain.Surface, next *currentMapFogState) bool {
	u := l.units
	if u == nil || u.fogState == nil || l.source == nil || u.fogSource != world.Fog() {
		return false
	}
	old := u.fogState
	updated := old.source
	updated.effect = next.effect
	if old == next || old.binding == nil || old.source != mapFogSourceOf(l.source) || updated != next.source ||
		old.effect.Identity() != next.effect.Identity() ||
		!old.sameWrites(&next.currentMapTextureMaterial, next.frame) {
		return false
	}
	a, b := old.binding.source, next.binding.source
	if a.Resident() != b.Resident() || !a.PixelData().SamePixelData(b.PixelData()) ||
		a.PixelData().UploadRevision() >= b.PixelData().UploadRevision() {
		return false
	}
	*old = *next
	l.mapFogState = old
	return true
}
