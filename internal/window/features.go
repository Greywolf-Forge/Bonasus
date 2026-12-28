//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

type FeatureReport struct {
	Owners, Models, Shapes, Triangles int
	Textures                          map[string]SceneTexture
	Unavailable                       map[string]string `json:",omitempty"`
}
type featureActor struct {
	motions       []*modelMotion
	tree          *nap.ModelTree
	parts         []spatialFigure
	revision      uint64
	root          [3]float32
	dynamicView   bool
	camera        vec3
	cameraCurrent bool
	cameraBearing float32
	report        FeatureReport
}

func (a *featureActor) release(w *Window, detach bool) {
	for i := range a.parts {
		a.parts[i].release(w, detach)
	}
}

func featureBodyShader(sh *nap.RestShape) (string, int, error) {
	mode, err := spatialDepthMode("cull_disabled", sh.Raster.Depth, false)
	if err != nil {
		return "", 0, err
	}
	return sceneMaterialShader(sh, mode)
}

func (a *featureActor) bindMotion(w *Window, i int) error {
	p := a.tree.Parts[i]
	channels, err := w.groundChannels(p)
	if err != nil {
		a.report.Unavailable[p.Path+"/animation"] = err.Error()
		return nil
	}
	play, err := p.BindMotion(channels)
	if err != nil || play == nil {
		return err
	}
	if a.motions == nil {
		a.motions = make([]*modelMotion, len(a.tree.Parts))
	}
	m := &modelMotion{play: play}
	a.motions[i] = m
	return play.Sample(0, &m.clock)
}

func (l *Land) createFeature(row terrain.FeatureInstance, plot float32) (result *featureActor, err error) {
	load := func(path string) (*nap.Rig, error) {
		v, e := l.window.groundSource("", path)
		if e != nil {
			return nil, e
		}
		return v.rig.WithSceneSkins(l.window.sceneSkinTechnique)
	}
	tree, e := row.ModelTree(load)
	if e != nil {
		return nil, e
	}
	a := &featureActor{tree: tree, root: row.Root, revision: row.Revision, report: FeatureReport{Owners: 1, Models: len(tree.Parts), Textures: map[string]SceneTexture{}, Unavailable: map[string]string{}}}
	defer func() {
		if err != nil {
			a.release(l.window, true)
		}
	}()

	if row.Scale == 0 {
		return a, nil
	}
	a.parts = make([]spatialFigure, len(tree.Parts))
	for i, p := range tree.Parts {
		f := &a.parts[i]
		f.mesh = p.Pose
		f.src = UnitFigure{Serial: row.Serial, Point: row.Root, Scale: row.Scale, PlotSize: plot, Yaw: row.Transform().Yaw}
		if e = l.bindModelPose(f, row.Light == 0); e != nil {
			return nil, e
		}
		a.dynamicView = a.dynamicView || p.NeedsCameraUpdate()
		if row.Model.Animated {
			if e = a.bindMotion(l.window, i); e != nil {
				return nil, fmt.Errorf("%s: %w", p.Path, e)
			}
		}
		if e = p.Apply(); e != nil {
			return nil, fmt.Errorf("%s: %w", p.Path, e)
		}
		if row.Light != -1 && row.Light != 0 {
			a.report.Unavailable[p.Path+"/lighting"] = fmt.Sprintf("source LightType %d", row.Light)
		}
		f.parts = make([]spatialPart, len(f.mesh.Shapes))
		for j := range f.mesh.Shapes {
			sh := &f.mesh.Shapes[j]
			if (sh.Hidden && !p.MayShow(sh.Object)) || len(sh.Positions) == 0 || len(sh.Data.TriangleIndices) == 0 {
				continue
			}
			key := fmt.Sprintf("%s/%s#%d", p.Path, sh.Name, sh.Object)
			sh, e = l.window.sceneShaderView(sh)
			if e != nil {
				return nil, fmt.Errorf("%s: %w", key, e)
			}
			sp := &f.parts[j]
			var code string
			var slot int
			var add *sourceDisplayOrdinaryOneOneEmission
			var skinMaps sceneSkinSamplers
			stage := f.mesh.SceneSkin(j)
			if stage != nil {
				code, skinMaps, e = l.window.sceneSkinShader(p.Path, sh, sp, stage)
			} else if l.units.sourceDisplayProfile == sourceDisplayMIXTypedADD && sourceDisplayOrdinaryOneOneCandidate(sh) {
				target, err := l.currentContourBaseTarget()
				if err != nil {
					return nil, err
				}
				if row.Light != 0 && row.Light != -1 {
					return nil, fmt.Errorf("%s: unsupported additive scene light %d", key, row.Light)
				}
				src := oneOneSource{scenePose: f.mesh, sceneSun: row.Light == 0}
				emission, base, err := src.emit(target, sh, sp, l.units.fogWidth, l.units.fogHeight)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", key, err)
				}
				emission.code = l.captureSpatialShader(emission.code)
				add, code, slot = &emission, emission.code, base
			} else if row.Light == 0 {
				code, slot, e = l.featureSunShader(sh, sp)
			} else if v := sh.Raster.Vertex; row.Light == -1 && v != nil && v.Light == 1 && v.Vertex == 2 && sh.Shader == "" && sh.Material != nil && sh.Texturing != nil && sh.Texturing.ApplyMode == 2 {
				if len(sh.Data.VertexColors) != len(sh.Positions) || !currentRigidSpecularQualified(sh) {
					e = errors.New("incomplete emissive feature streams")
				} else {
					code, slot, e = sampledEmissiveProgram(sh, sp, l.units.fogWidth, l.units.fogHeight, true)
				}
			} else {
				code, slot, e = featureBodyShader(sh)
			}
			if e != nil {
				a.report.Unavailable[key] = e.Error()
				continue
			}
			var tex cachedTexture
			if override := p.TextureFor(sh.Object); slot >= 0 && override != "" {
				tex, e = l.window.loadSourceTexture(override)
			} else if slot >= 0 {
				tex, e = l.window.loadModelTexture(p.Path, sh.TextureFiles[slot])
			}
			if e != nil {
				a.report.Unavailable[key] = e.Error()
				continue
			}
			var layers sceneLayers
			if stage == nil {
				code, layers, e = l.window.loadSceneLayers(p.Path, sh, sp, code)
			}
			if e != nil {
				a.report.Unavailable[key] = e.Error()
				continue
			}
			sp.bodyClass = l.source.TerrainBodyClass(13)
			sp.bodyPriority = row.RenderPriority
			sp.points = make([][3]float32, len(sh.Positions))
			convertPositions(f.src, sh, sp.points, l)
			if add != nil {
				e = l.window.createSourceDisplayOrdinaryOneOnePartUnder(l.units.port, sh, sp, tex, slot, *add)
			} else {
				if row.Light != 0 && sp.currentLight == nil {
					code = tileShader(code, l.units.fogWidth, l.units.fogHeight, false)
				}
				e = l.createSpatialPart(sh, sp, tex, l.captureSpatialShader(code), slot)
			}
			if e != nil {
				return nil, fmt.Errorf("%s: %w", key, e)
			}
			if e = layers.bind(l.window, sp, sh); e != nil {
				return nil, fmt.Errorf("%s: %w", key, e)
			}
			if stage != nil {
				if e = skinMaps.bind(l.window, sp); e != nil {
					return nil, e
				}
				for _, tex := range skinMaps {
					if tex.ref != nil {
						a.report.Textures[tex.info.Path] = tex.info
					}
				}
			} else if row.Light == 0 {
				if e = l.bindFeatureSun(sp, sh, f.src.Yaw); e != nil {
					return nil, e
				}
			}
			if stage == nil && sp.currentLight != nil && row.Light == -1 {
				s := scene{w: l.window}
				sp.publishMaterialColors(&s, sh.Material, false)
				if s.err != nil {
					return nil, s.err
				}
			}
			a.report.Shapes++
			a.report.Triangles += len(sh.Data.TriangleIndices) / 3
			if i < len(a.motions) && a.motions[i] != nil {
				m := a.motions[i]
				m.layers = layers.addReaders(m.layers, j)
			}
			if tex.ref != nil {
				a.report.Textures[tex.info.Path] = tex.info
			}
			for k := range layers {
				if layers[k].ref != nil {
					info := layers[k].info
					a.report.Textures[info.Path] = info
				}
			}
		}
		if l.capture != nil {
			s := scene{w: l.window}
			l.setCaptureAspect(&s, f)
			if s.err != nil {
				return nil, s.err
			}
		}
		if e = l.placeFigure(f); e != nil {
			return nil, e
		}
	}
	a.camera, a.cameraBearing = l.unitCameraEye(), l.bearing
	a.cameraCurrent = true
	return a, nil
}

func (l *Land) drawFeatures(rows []terrain.FeatureInstance, grid *terrain.Relief, fogChanged bool, light *nap.CurrentLightCapture) error {
	u := l.units
	if u.features == nil && len(rows) == 0 {
		return nil
	}
	if len(rows) > 0 && grid == nil {
		return errors.New("feature placements need source landscape")
	}
	if u.features == nil {
		u.features = map[uint64]*featureActor{}
	}
	report := &FeatureReport{Textures: map[string]SceneTexture{}, Unavailable: map[string]string{}}
	l.report.Features = report
	live := make(map[uint64]bool, len(rows))
	for _, row := range rows {
		live[row.Serial] = true
		old := u.features[row.Serial]
		a := old
		replaced := a == nil || a.revision != row.Revision
		if replaced {
			var e error
			a, e = l.createFeature(row, grid.PlotSize())
			if e != nil {
				return fmt.Errorf("feature %d %s: %w", row.Serial, row.Model.Path, e)
			}
			if old != nil {
				old.release(l.window, true)
			}
			u.features[row.Serial] = a
		}
		for i := range a.parts {
			f := &a.parts[i]
			if row.Root != a.root {
				f.src.Point = row.Root
				if e := l.placeFigure(f); e != nil {
					return e
				}
			}
			for j := range f.parts {
				part := &f.parts[j]
				if part.mesh != nil {
					if err := l.window.bindSceneSkinLight(f, j, light); err != nil {
						return err
					}

					if err := l.bindUnitMapFog(part, [3]float32{}); err != nil {
						return err
					}
				}
			}
		}
		if a.root != row.Root {
			a.cameraCurrent = false
		}
		a.root = row.Root
		report.Owners++
		report.Models += a.report.Models
		report.Shapes += a.report.Shapes
		report.Triangles += a.report.Triangles
		for k, v := range a.report.Textures {
			report.Textures[k] = v
		}
		for k, v := range a.report.Unavailable {
			report.Unavailable[k] = v
		}
	}
	for id, a := range u.features {
		if !live[id] {
			a.release(l.window, true)
			delete(u.features, id)
		}
	}
	return nil
}

func (l *Land) animateFeatures(delta float32) error {
	eye := l.unitCameraEye()
	for _, a := range l.units.features {
		cameraChanged := a.dynamicView && (!a.cameraCurrent || a.camera != eye || a.cameraBearing != l.bearing)
		if a.motions == nil && !cameraChanged {
			continue
		}

		for i, p := range a.tree.Parts {
			f := &a.parts[i]
			if a.motions != nil && a.motions[i] != nil {
				if err := l.advanceModelPose(f, a.motions[i], delta); err != nil {
					return fmt.Errorf("%s: %w", p.Path, err)
				}
				continue
			}
			if !p.HasAnimatedParent() && (!cameraChanged || !p.NeedsCameraUpdate()) {
				continue
			}
			if e := l.bindFigureCamera(f); e != nil {
				return e
			}
			if e := p.Apply(); e != nil {
				return e
			}
			if e := l.updateSpatialParts(f); e != nil {
				return e
			}
		}
		a.camera, a.cameraBearing = eye, l.bearing
		a.cameraCurrent = true
	}
	return nil
}
