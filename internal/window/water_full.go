//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"image"
	"strings"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/silvestris"
	"bonasusx5/internal/terrain"
)

type fullWaterMaterial struct {
	source   terrain.WaterMaterial
	textures waterTextures
	program  waterProgram
	targets  [2]waterTarget
	cold     *currentWaterColdPair
	recorded *currentWaterRecording
	applied  *presentation.UnitFramePublication
	prepared *fxcontract.WaterPreparedPairV2
	frame    presentation.UnitFrame
	failure  error
	retiring bool
}

func fullWaterShader() string {
	code := strings.Replace(projectedWaterShader, "uniform sampler2D wave_normals",
		"uniform float water_captures_ready=0.;\nuniform sampler2D wave_normals", 1)
	return strings.Replace(code, "if(water_source_active<0.5 || map_fog_active<0.5)",
		"if(water_captures_ready<0.5 || water_source_active<0.5 || map_fog_active<0.5)", 1)
}

func (l *Land) prepareFullWater(src *terrain.Surface, light *preparedLight) error {
	material, exists := src.WaterSource()
	if !exists || material.Plan.Capability != fxcontract.WaterColonization {
		return nil
	}
	if _, err := fxcontract.WaterSamplers(material.Plan); err != nil {
		return err
	}
	if material.Technique.Capability != fxcontract.WaterColonization ||
		material.Technique.Version != material.Plan.Version ||
		material.Technique.Fallback != fxcontract.FallbackBTS319 && material.Technique.Fallback != fxcontract.FallbackReject {
		return errors.New("full Water constructor has no matching resolved declaration")
	}
	if l.capture != nil || src.IsCaptureFog() || light == nil || light.grid == nil {
		return errors.New("full Water constructor requires the existing ordinary mapped landscape")
	}
	if l.fullWater != nil {
		return errors.New("Land already owns a full Water constructor prefix")
	}
	actual, err := l.window.RendererIdentity()
	if err != nil {
		return err
	}
	if actual.Backend != RendererForwardPlus || actual.Method != "forward_plus" || actual.Driver != "vulkan" {
		return errors.New("the full Water material has no qualified lowering on this actual renderer")
	}
	if l.window.textures.waterCatalog == nil {
		return errors.New("full Water constructor has no borrowed material input catalog")
	}
	full := &fullWaterMaterial{source: material}
	l.fullWater = full
	full.textures, err = l.window.prepareWaterTextures(l.window.textures.waterCatalog, material.Appearance)
	if err != nil {
		return err
	}
	code := fullWaterShader()
	if err := l.window.checkSpatialMaterialBudget(code); err != nil {
		return err
	}
	if err := full.program.retain(l.window, code); err != nil {
		return err
	}
	for i := range full.targets {
		if err := l.window.createWaterTarget(&full.targets[i], material.Plan.TargetSide); err != nil {
			return fmt.Errorf("Water target %d constructor: %w", i, err)
		}
	}
	a, b := full.targets[0].initial, full.targets[1].initial
	if a.window != b.window || a.image == b.image || a.group == b.group || a.camera == b.camera {
		return errors.New("Water pair does not own two distinct images, groups and capture cameras in the same Window")
	}
	return nil
}

func (l *Land) fullWaterSource() (*fullWaterMaterial, error) {
	if l == nil || l.source == nil || l.fullWater == nil || l.waterClock == nil || l.waterClock.grid == nil {
		return nil, errors.New("full Water has no live material constructor")
	}
	full := l.fullWater
	source, ok := l.source.WaterSource()
	if !ok || source != full.source || full.textures.owner != l.window ||
		full.program.window != l.window || full.program.native == nil ||
		full.textures.generation != l.window.textures.generation ||
		l.window.textures.byPath == nil || l.window.textures.waterCatalog == nil {
		return nil, errors.New("full Water material, input catalog or resource generation changed")
	}
	if full.retiring {
		return nil, errors.Join(full.failure, errors.New("full Water owns an unfinished retirement"))
	}
	if full.failure != nil {
		return nil, full.failure
	}
	return full, nil
}

func (l *Land) closeFullWater() error {
	if l.fullWater == nil {
		return nil
	}
	if err := l.window.check(); err != nil {
		return err
	}
	full := l.fullWater
	full.retiring = true
	full.applied = nil
	full.prepared = nil
	full.recorded = nil

	for i := len(full.targets) - 1; i >= 0; i-- {
		if err := l.window.releaseWaterTarget(&full.targets[i]); err != nil {
			full.failure = errors.Join(full.failure, fmt.Errorf("Water target %d retirement: %w", i, err))
			return full.failure
		}
	}
	if err := full.program.release(); err != nil {
		full.failure = errors.Join(full.failure, fmt.Errorf("Water Shader retirement: %w", err))
		return full.failure
	}
	l.fullWater = nil
	return nil
}

func (l *Land) plotFullWater(src *terrain.Surface, area image.Rectangle, layer int, patch *plotPatch, light *preparedLight) error {
	full, err := l.fullWaterSource()
	if err != nil {
		return err
	}
	if layer != mappedGroundLayer {
		return errors.New("full Water is not a private Plot/minimap material")
	}
	geometry, err := src.SpatialWaterRegion(area, terrain.Atlas{
		Width: int(full.textures.coast.info.Width), Height: int(full.textures.coast.info.Height),
	})
	if err != nil || len(geometry.Indices) == 0 {
		return err
	}
	height, plot := light.grid.WaterElevation(), light.grid.PlotSize()
	if !(plot > 0) || !currentTextureFinite(float64(height/plot)) {
		return errors.New("full Water geometry has no finite actual landscape scale")
	}
	mesh := plotGeometry{point: geometry.Points, uv: geometry.UV, light: geometry.Mouth, indices: geometry.Indices}
	patch.waterQuads, patch.suppressed = geometry.Quads, geometry.SuppressedWavePatches
	patch.ground.parts = append(patch.ground.parts, spatialPart{})
	part := &patch.ground.parts[len(patch.ground.parts)-1]
	s := scene{w: l.window}
	part.node = s.add(l.units.port, "MeshInstance3D")
	s.set(part.node, "set_layer_mask", layer)
	if s.err != nil {
		return s.err
	}
	fog, err := l.prepareMapFog(src)
	if err != nil {
		return err
	}
	peer, err := l.canonicalWaterPeer(fog)
	if err != nil {
		return err
	}
	if peer != nil {
		if err = full.shareRegionMaterial(part, mesh, peer); err != nil {
			return err
		}
	} else {
		if err = l.uploadPlotMesh(part, mesh, full.textures.coast, fullWaterShader()); err != nil {
			return err
		}
		if err = l.bindFullWaterTextures(part, full); err != nil {
			return err
		}
	}
	if err := l.bindSpatialMapFog(part, fog, fog.frame); err != nil {
		return err
	}
	s.set(part.material, "set_render_priority", immediateWorldPriority(ordinaryWaterClass))
	if s.err != nil {
		return s.err
	}
	patch.water = part.material
	if err := l.samplePlotWater(patch.water); err != nil {
		return err
	}
	if l.report.Water == nil {
		l.report.Water = &WaterReport{
			ProcessClass: ordinaryWaterClass, Base: full.textures.normal.info,
			Coast: full.textures.coast.info, Elevation: height,
		}
	}
	l.recordWaterSample()
	return nil
}

func (l *Land) canonicalWaterPeer(fog *currentMapFogState) (*spatialPart, error) {
	if !silvestris.X2() || l.mapped == nil || fog == nil {
		return nil, nil
	}
	for _, region := range l.mapped.chunks {
		_, part, err := region.groundParts()
		if err != nil {
			return nil, err
		}
		if part != nil && part.mapFogBound && part.mapFogMaterial == part.material &&
			part.mapFogTail == nil && part.mapFogFrame == fog.frame &&
			part.mapFogState.sameWrites(&fog.currentMapTextureMaterial, fog.frame) {
			return part, nil
		}
	}
	return nil, nil
}

func (l *Land) bindFullWaterTextures(part *spatialPart, full *fullWaterMaterial) error {
	if err := full.program.requireMaterial(part); err != nil {
		return err
	}
	for _, item := range []struct {
		name    string
		texture cachedTexture
	}{
		{"wave_normals", full.textures.normal}, {"coast_fade", full.textures.coast},
		{"water_grid", full.textures.grid}, {"water_sky", full.textures.environment},
	} {
		if err := bindSpatialTexture(part, item.name, item.texture); err != nil {
			return err
		}
	}
	for i, name := range waterSamplerNames() {
		texture, err := full.targets[i].texture()
		if err != nil {
			return err
		}
		if err := bindSpatialTexture(part, name, texture); err != nil {
			return err
		}
	}
	s := scene{w: l.window}
	s.set(part.material, "set_shader_parameter", "water_captures_ready", float64(0))
	if s.err != nil {
		return s.err
	}
	_, err := full.observeConsumerBinding(part)
	return err
}

func (l *Land) eachFullWaterPart(call func(*spatialPart) error) error {
	if l.mapped != nil {
		for _, region := range l.mapped.chunks {
			_, water, err := region.groundParts()
			if err != nil {
				return err
			}
			if water != nil {
				if err := call(water); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (l *Land) rebindFullWaterRegions() error {
	if l.fullWater == nil {
		return nil
	}
	full, err := l.fullWaterSource()
	if err != nil {
		return err
	}
	full.applied = nil
	full.prepared = nil
	full.recorded = nil
	err = l.eachFullWaterPart(func(part *spatialPart) error {
		return l.bindFullWaterTextures(part, full)
	})
	if err != nil {
		full.failure = err
	}
	return err
}

func (w *Window) closeFullWaterLands() error {
	for land := range w.liveLands {
		if land.fullWater != nil {
			if err := land.Close(); err != nil {
				return err
			}
		}
	}
	return nil
}

func (w *Window) hasLiveFullWaterMaterials() bool {
	for land := range w.liveLands {
		if land.fullWater != nil {
			return true
		}
	}
	return false
}

func (l *Land) retainWaterTargets(previous *Land) error {
	next, old := l.fullWater, previous.fullWater
	if old == nil || next == nil || old.source != next.source || previous.unitFrameIncarnation == 0 ||
		(l.unitFrameIncarnation != 0 && l.unitFrameIncarnation != previous.unitFrameIncarnation) {
		return nil
	}
	if _, err := previous.fullWaterSource(); err != nil {
		return err
	}
	if _, err := l.fullWaterSource(); err != nil {
		return err
	}
	if old.cold != nil || next.cold != nil || next.recorded != nil || next.applied != nil ||
		old.recorded != nil && (!old.recorded.endChecked || old.recorded.owner != previous) {
		return errors.New("cannot move Water targets during an unfinished draw")
	}
	for _, pair := range []*fullWaterMaterial{old, next} {
		for i := range pair.targets {
			t := &pair.targets[i]
			if err := t.requireUnheld(); err != nil {
				return err
			}
			if t.scene.owner != l.window || !t.scene.ready || t.scene.failure != nil {
				return errors.New("cannot move an unavailable Water scene")
			}
		}
	}

	old.applied, old.prepared, old.recorded = nil, nil, nil
	old.frame = presentation.UnitFrame{}
	l.fullWater, previous.fullWater = old, next
	return nil
}
