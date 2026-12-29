//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"slices"
	"strings"
)

type TileSceneReport struct {
	Occurrences, Drawn, Shapes, Triangles, CutContours int
	Assets                                             map[string]nap.AssetRef
	Textures                                           map[string]SceneTexture
	Unavailable                                        map[string]string   `json:",omitempty"`
	RecoveredLeafQuads                                 int                 `json:",omitempty"`
	FirstContourRefusal                                *TileContourRefusal `json:",omitempty"`
}

type TileContourRefusal struct {
	Occurrence                          terrain.TileInstance
	AssetRef                            nap.AssetRef
	ShapeObject                         uint32
	ShapeName, Shader                   string
	ShaderImplementation                int32
	Vertex, ComputedIndex, ContourCount int
	ColorBits                           [4]uint32
}
type tileSourceKey struct {
	path        string
	trees, pose bool
}
type tileSource struct {
	model *nap.TileModel
	issue string
}
type tileFigure struct {
	refractable            bool
	waterRadius            float64
	cuts                   []lsystem.Circle
	externalCuts, plotCuts []lsystem.Circle
	cutsEnabled            bool
	cutContours            int
	contoured              bool
	treeFog                *presentation.Visibility
	hiddenContours         uint64
	bound                  lsystem.SceneBound
	waves                  []waveMotion
	motion                 *modelMotion
	phase                  float32
	figure                 spatialFigure
	grid                   *terrain.Relief
	shaders, triangles     int
	asset                  nap.AssetRef
	textures               []SceneTexture
	issue                  string
	recoveredLeafQuads     int
	contourRefusal         *TileContourRefusal
}

func (w *Window) tileSource(a terrain.TileInstance) tileSource {
	key := tileSourceKey{path: a.Model.Path, trees: a.Family == terrain.TreeTile, pose: a.Family == terrain.PlotTile || a.Family == terrain.HalfTile && a.Model.Animated}
	if v, ok := w.textures.tileModels[key]; ok {
		return v
	}
	m, e := nap.LoadTileSource(w.textures.catalog, key.path, key.trees, key.pose)
	if e == nil && m.Channels != nil {
		m.Channels, e = m.Channels.WithSceneSkins(w.sceneSkinTechnique)
	}
	v := tileSource{model: m}
	if e != nil {
		v.issue = e.Error()
	}
	w.textures.tileModels[key] = v
	return v
}

func tileShader(source string, fw, fh int, trees bool) string {
	return mapSpatialShader(source, fw, fh, trees, false)
}

func tileBodyShader(sh *nap.RestShape) (string, int, error) {
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", 0, err
	}
	return spatialShader(sh, [3]float32{}, raster, spatialMaterial)
}

func mapSpatialShader(source string, fw, fh int, trees, rawColor bool) string {
	return mapSpatialMaterial(source, fw, fh, trees, rawColor, true)
}

func mapSpatialMaterial(source string, fw, fh int, trees, rawColor, clipBlack bool) string {
	return emitMapSpatialMaterial(source, fw, fh, trees, rawColor, clipBlack, "", "", false)
}

const mapSpatialFogDeclaration = mapFogProjectionDeclaration + "varying highp vec2 fog_uv;\n"

var projectedFogSample = fmt.Sprintf("(CAMERA_VISIBLE_LAYERS & %du)!=0u ? vec3(1.) : "+mapFogProjectedRGB, plotGroundLayer)

func mapSpatialFogSample(_, _ int) string { return projectedFogSample }

func emitMapSpatialMaterial(source string, fw, fh int, trees, rawColor, clipBlack bool, lighting, primary string, split bool) string {
	return emitMapSpatialAt(source, fw, fh, trees, rawColor, clipBlack, lighting, primary, split, mapModelPosition)
}

const mapModelPosition = "(MODEL_MATRIX*vec4(VERTEX,1.)).xyz"

func emitMapSpatialAt(source string, fw, fh int, trees, rawColor, clipBlack bool, lighting, primary string, split bool, position string) string {
	var colorDecl, colorBody, treeDecl, treeBody, splitDecl, splitExpr, clip string
	if rawColor {
		colorDecl = "varying vec4 source_color0;\n"
		colorBody = "source_color0=CUSTOM3;"
	}
	if trees {
		treeDecl = "uniform int hidden_lo=0;uniform int hidden_hi=0;varying float contour_kill;\n"
		treeBody = "VERTEX.x+=sin(TIME+UV2.x)*UV2.y*0.03;" +
			"int slot=int(UV2.x);uint hidden=uint(slot<32?hidden_lo:hidden_hi);" +
			"contour_kill=(hidden & (1u<<uint(slot & 31)))!=0u?-1.:VERTEX.y+80.;"
	}
	if split {
		splitDecl = "uniform bool current_split_fog=true;"
		splitExpr = "current_split_fog ? vec3(1.0) : "
	}
	if clipBlack {
		clip = "if(all(lessThanEqual(fog,vec3(0.))))discard;"
	}
	var buf [17]shaderEdit
	edits := buf[:0]
	if at := strings.Index(source, "void fragment()"); at >= 0 {
		for _, chunk := range [...]string{lighting, mapSpatialFogDeclaration, colorDecl, treeDecl, splitDecl, "void vertex(){", primary, colorBody, treeBody, "fog_uv=projected_map_fog(" + position + ");}\n"} {
			if chunk != "" {
				edits = append(edits, insertAt(at, chunk))
			}
		}
	}
	if at := strings.Index(source, "float alpha="); trees && at >= 0 {
		edits = append(edits, insertAt(at, "if(contour_kill<0.) discard;"))
	}
	if at := strings.Index(source, "ALBEDO="); at >= 0 {
		edits = append(edits, insertAt(at, "vec3 fog="), insertAt(at, splitExpr), insertAt(at, mapSpatialFogSample(fw, fh)), insertAt(at, ";"), insertAt(at, clip), insertAt(at+len("ALBEDO="), "fog*"))
	}
	return editShaderText(source, edits...)
}

func (l *Land) buildTile(a terrain.TileInstance, grid *terrain.Relief, fw, fh int, world *terrain.Surface, retained []lsystem.Circle, hasRetained bool) (*tileFigure, error) {
	return l.buildTileMaterial(a, grid, fw, fh, world, retained, hasRetained, l.fullWater != nil)
}

func (l *Land) buildTileMaterial(a terrain.TileInstance, grid *terrain.Relief, fw, fh int, world *terrain.Surface, retained []lsystem.Circle, hasRetained, refract bool) (*tileFigure, error) {
	t := &tileFigure{grid: grid, refractable: refract && a.Family == terrain.HalfTile}
	if a.Model.RiverArt || a.Model.Animated && a.Family == terrain.TreeTile {
		t.issue = "river art or animated forest requires its native manager"
		return t, nil
	}
	switch a.Family {
	case terrain.WaveTile:
		return l.buildWave(a, t, fw, fh)
	case terrain.HalfTile, terrain.TreeTile, terrain.PlotTile:
	default:
		t.issue = fmt.Sprintf("unbound tile family %d", a.Family)
		return t, nil
	}
	model := l.window.tileSource(a)
	if model.issue != "" {
		t.issue = model.issue
		return t, nil
	}
	m := model.model
	t.asset = m.AssetRef
	origin, plotSize := grid.VertexOrigin(a.At)
	if a.Family == terrain.PlotTile {
		origin = a.PlotPoint
	}
	if len(m.Contours) > 64 {
		t.issue = "authored contour table exceeds the source shader uniform bank"
		return t, nil
	}
	t.contoured = a.Family == terrain.TreeTile && m.Contours != nil
	var mask *lsystem.Region
	if t.contoured {
		body, err := m.Spatial.At(origin, a.Model.Rotation)
		if err != nil {
			return nil, err
		}
		t.bound = body.Bound
		t.externalCuts = l.treeCircles(t.bound)
		t.cutsEnabled = l.window.textures.catalog.CutTrees()
		t.plotCuts = retained
		if !hasRetained {
			t.plotCuts = world.ForestPlotCuts(t.bound, t.cutsEnabled)
		}
		t.cuts = append(slices.Clone(t.externalCuts), t.plotCuts...)
		mask, err = lsystem.NewRegion(t.cuts, 10)
		if err != nil {
			return nil, err
		}
	}
	heights := make([]float32, len(m.Contours))
	for i, v := range m.Contours {
		z, cut, e := grid.TreeHeight(origin, [2]float32{v.X, v.Y}, i, mask)
		if e != nil {
			return nil, e
		}
		if cut {
			t.cutContours++
		}
		heights[i] = z
	}
	if t.contoured && a.Model.Rotation != 0 {
		t.issue = "rotated tree contour sampling unqualified"
		return t, nil
	}
	f := &t.figure
	f.src = UnitFigure{Point: origin, PlotSize: plotSize, Scale: 1, Yaw: -float32(a.Model.Rotation) * float32(math.Pi*.5)}
	shapes, offset := m.Shapes, m.Origin
	if m.Channels != nil {
		if err := l.startTilePose(t, m.Channels, a); err != nil {
			return nil, fmt.Errorf("%s: %w", a.Model.Path, err)
		}
		shapes, offset = f.mesh.Shapes, nap.NIFVec3{}
	}
	f.parts = make([]spatialPart, len(shapes))
	for i := range shapes {
		sh := &shapes[i]
		if (sh.Hidden && (t.motion == nil || !t.motion.play.MayShow(sh.Object))) || len(sh.Positions) == 0 || len(sh.Data.TriangleIndices) == 0 {
			continue
		}
		part := &f.parts[i]
		var e error
		var code string
		var slot int
		var skinMaps sceneSkinSamplers
		var add *sourceDisplayOrdinaryOneOneEmission
		stage := f.mesh.SceneSkin(i)
		if stage != nil {
			code, skinMaps, e = l.window.sceneSkinShader(a.Model.Path, sh, part, stage)
		} else if a.Family == terrain.HalfTile && l.units.sourceDisplayProfile == sourceDisplayMIXTypedADD && sourceDisplayOrdinaryOneOneCandidate(sh) {
			target, err := l.currentContourBaseTarget()
			if err != nil {
				f.release(l.window, true)
				return nil, err
			}
			src := oneOneSource{reader: oneOneTileDiffuse, scenePose: f.mesh}
			emission, base, err := src.emit(target, sh, part, fw, fh)
			if err != nil {
				f.release(l.window, true)
				return nil, fmt.Errorf("%s/%s#%d: %w", a.Model.Path, sh.Name, sh.Object, err)
			}
			add, code, slot = &emission, emission.code, base
		} else {
			code, slot, e = l.tileShapeShader(a, sh, part, fw, fh, t.contoured)
		}
		if e != nil {
			t.issue = e.Error()
			break
		}
		tex, e := l.window.loadModelTexture(a.Model.Path, sh.TextureFiles[slot])
		if e != nil {
			t.issue = e.Error()
			break
		}
		var layers sceneLayers
		if stage == nil && a.Family == terrain.PlotTile {
			code, layers, e = l.window.loadSceneLayers(a.Model.Path, sh, part, code)
			if e != nil {
				t.issue = e.Error()
				break
			}
		}
		switch a.Family {
		case terrain.TreeTile:
			part.bodyClass = 13
		case terrain.HalfTile:
			part.bodyClass = l.source.TerrainBodyClass(2)
			part.bodyPriority = int32(a.Feature)
		case terrain.PlotTile:
			part.bodyClass = 11
		}
		part.points = make([][3]float32, len(sh.Positions))
		if t.contoured {
			part.auxUV = make([][2]float32, len(sh.Positions))
		}
		quadEnd, quadIndex := 0, 0
		for j, v := range sh.Positions {
			z := v.Z - offset.Z
			if t.contoured {
				if len(sh.Data.VertexColors) != len(sh.Positions) {
					t.issue = "missing tree contour vertex colors"
					break
				}
				n := int(sh.Data.VertexColors[j].X * 256)
				if j < quadEnd {
					n = quadIndex
				} else if n == 256 {
					if index, ok := leafQuadContour(&sh.Data, j, len(heights)); ok {
						quadEnd, quadIndex = j+4, index
						n = index
						t.recoveredLeafQuads++
					}
				}
				if n < 0 || n >= 64 {
					t.issue = fmt.Sprintf("tree shader constant %d outside the source contour uniform bank", n)
					color := sh.Data.VertexColors[j]
					t.contourRefusal = &TileContourRefusal{
						Occurrence: a, AssetRef: t.asset,
						ShapeObject: sh.Object, ShapeName: sh.Name, Shader: sh.Shader,
						ShaderImplementation: sh.ShaderImplementation,
						Vertex:               j, ComputedIndex: n, ContourCount: len(m.Contours),
						ColorBits: [4]uint32{math.Float32bits(color.X), math.Float32bits(color.Y), math.Float32bits(color.Z), math.Float32bits(color.W)},
					}
					break
				}
				part.auxUV[j] = [2]float32{float32(n), z}
				if n < len(heights) {
					z += heights[n]
				} else {
					z -= 200
				}
			}
			part.points[j] = [3]float32{v.X - offset.X, z, offset.Y - v.Y}
		}
		if t.issue != "" {
			break
		}

		code = l.captureSpatialShader(code)
		if t.refractable {
			code, e = waterHalfProgram(code, fw, fh)
			if e != nil {
				f.release(l.window, true)
				return nil, e
			}
			part.currentColorCode = code
			part.groundVersion = new(waterGroundVersion)
			for _, point := range part.points {
				x, y, z := float64(point[0]), float64(point[1]), float64(point[2])
				t.waterRadius = math.Max(t.waterRadius, math.Sqrt(x*x+y*y+z*z))
			}
		}
		if add != nil {
			add.code, add.refractable = code, t.refractable
			e = l.window.createSourceDisplayOrdinaryOneOnePartUnder(l.units.port, sh, part, tex, slot, *add)
		} else {
			e = l.createSpatialPart(sh, part, tex, code, slot)
		}
		if e != nil {
			f.release(l.window, true)
			return nil, fmt.Errorf("%s/%s#%d: %w", a.Model.Path, sh.Name, sh.Object, e)
		}
		if stage != nil {
			if e = skinMaps.bind(l.window, part); e != nil {
				f.release(l.window, true)
				return nil, e
			}
			for _, tex := range skinMaps {
				if tex.ref != nil {
					t.textures = append(t.textures, tex.info)
				}
			}
		} else if a.Family == terrain.PlotTile {
			if e = layers.bind(l.window, part, sh); e != nil {
				f.release(l.window, true)
				return nil, e
			}
			if t.motion != nil {
				t.motion.layers = layers.addReaders(t.motion.layers, i)
			}
			t.textures = layers.appendTextures(t.textures)
			if e = l.bindFeatureSun(part, sceneSunView(sh), f.src.Yaw); e != nil {
				f.release(l.window, true)
				return nil, e
			}
		}
		if t.refractable {
			s := scene{w: l.window}
			s.set(part.material, "set_shader_parameter", "source_half_target", float64(0))
			if s.err != nil {
				f.release(l.window, true)
				return nil, s.err
			}
		}
		t.shaders++
		t.triangles += len(sh.Data.TriangleIndices) / 3
		t.textures = append(t.textures, tex.info)
	}
	if t.issue != "" {
		t.motion = nil
		f.release(l.window, true)
		t.shaders, t.triangles = 0, 0
		t.textures = nil
		return t, nil
	}
	if e := l.placeFigure(f); e != nil {
		f.release(l.window, true)
		return nil, e
	}
	if l.capture != nil {
		s := scene{w: l.window}
		l.setCaptureAspect(&s, f)
		if s.err != nil {
			f.release(l.window, true)
			return nil, s.err
		}
	}
	return t, nil
}

func (l *Land) bindTreeDisclosure(t *tileFigure, a terrain.TileInstance, world *terrain.Surface) error {
	v := world.Fog()
	if world.IsCaptureFog() {
		v = nil
	}
	if t.treeFog == v {
		return nil
	}
	var hidden uint64
	if v != nil {
		for i, root := range l.window.tileSource(a).model.Contours {
			if !world.TreeRootKnown(a.At, root.X, root.Y) {
				hidden |= uint64(1) << i
			}
		}
	}
	if changed := t.hiddenContours ^ hidden; changed != 0 {
		s := scene{w: l.window}
		for i := range t.figure.parts {
			part := &t.figure.parts[i]
			if part.mesh == nil {
				continue
			}
			if uint32(changed) != 0 {
				s.set(part.material, "set_shader_parameter", "hidden_lo", int32(hidden))
			}
			if changed>>32 != 0 {
				s.set(part.material, "set_shader_parameter", "hidden_hi", int32(hidden>>32))
			}
			if s.err != nil {
				return s.err
			}
		}
		t.hiddenContours = hidden
	}
	t.treeFog = v
	return nil
}

func (l *Land) syncSpatialFog(world *terrain.Surface) (bool, error) {
	state, err := l.prepareMapFog(world)
	if err != nil {
		return false, err
	}
	u := l.units
	changed := u.fogState != state
	u.fogSource, u.fogState = world.Fog(), state
	u.fog, u.fogWidth, u.fogHeight = state.native, state.width, state.height
	return changed, nil
}
func (l *Land) DrawTileArt(world *terrain.Surface, width, height int, mask presentation.RenderMask) error {
	return l.drawTileArt(world, width, height, mask, l.fullWater != nil)
}

func (l *Land) drawTileArt(world *terrain.Surface, width, height int, mask presentation.RenderMask, refract bool) error {
	defer l.window.holdRenderer()()
	l.worldMask = mask
	bridges := world.Bridges()
	features := world.Features()
	bodies := world.PlotOwners()
	tileCount := world.TileCount()
	if len(features) == 0 && tileCount == 0 && len(bodies) == 0 && len(bridges.Instances) == 0 && len(world.Walls().Groups) == 0 && (l.units == nil || len(l.units.tiles) == 0 && len(l.units.plotOwners) == 0 && len(l.units.walls) == 0 && len(l.units.wallGroups) == 0 && len(l.units.features) == 0) {
		return nil
	}
	grid, _ := world.LightingSource()
	report := &TileSceneReport{Occurrences: tileCount, Assets: make(map[string]nap.AssetRef), Textures: make(map[string]SceneTexture), Unavailable: make(map[string]string)}
	l.report.TileArt = report
	if e := l.unitViewport(width, height); e != nil {
		return e
	}
	u := l.units
	if u.tiles == nil {
		u.tiles = make(map[terrain.TileInstance]*tileFigure)
	}
	used := make(map[terrain.TileInstance]bool, tileCount)
	u.animatedTilesKnown = false
	fogChanged, e := l.syncSpatialFog(world)
	if e != nil {
		return e
	}

	fog := u.fogState
	if e := l.drawFeatures(features, grid, fogChanged, world.SceneLight()); e != nil {
		return e
	}
	if e := l.drawWalls(world, mask, fogChanged); e != nil {
		return e
	}
	if e := l.drawBridges(world, bridges, mask, fogChanged); e != nil {
		return e
	}
	if e := l.drawPlotBodies(world, bodies, fogChanged); e != nil {
		return e
	}
	var plotChanges []terrain.PlotCircleChange
	if l.capture == nil {
		plotChanges, e = world.PlotCircleChanges()
		if e != nil {
			return e
		}
	}
	for a := range world.TileEntries() {
		if grid == nil {
			report.Unavailable[a.Model.Path] = "BTS landscape height source unavailable"
			continue
		}
		if used[a] {
			return errors.New("duplicate TileArt occurrence")
		}
		t := u.tiles[a]
		created := t == nil || t.grid != grid || t.refractable != (a.Family == terrain.HalfTile && refract)
		var plotCuts []lsystem.Circle
		hasRetained := false
		if !created && t.contoured && t.issue == "" {
			enabled := l.window.textures.catalog.CutTrees()
			created = enabled != t.cutsEnabled || !slices.Equal(t.externalCuts, l.treeCircles(t.bound))
			if !created && len(plotChanges) != 0 {
				origin, _ := grid.VertexOrigin(a.At)
				plotCuts = world.NotifiedForestCuts(t.bound, origin, t.plotCuts, plotChanges, enabled)
				hasRetained = true
				created = !slices.Equal(t.plotCuts, plotCuts)
			}
		}
		if created {
			if t != nil {
				t.figure.release(l.window, true)
				delete(u.tiles, a)
			}
			t, e = l.buildTileMaterial(a, grid, u.fogWidth, u.fogHeight, world, plotCuts, hasRetained, refract)
			if e != nil {
				return e
			}
			u.tiles[a] = t
		}
		used[a] = true
		if t.issue != "" {
			report.Unavailable[a.Model.Path] = t.issue
			if report.FirstContourRefusal == nil && t.contourRefusal != nil {
				observation := *t.contourRefusal
				report.FirstContourRefusal = &observation
			}
			continue
		}
		if t.shaders == 0 {
			continue
		}
		if t.contoured {
			if err := l.bindTreeDisclosure(t, a, world); err != nil {
				return err
			}
		}
		for i := range t.figure.parts {
			part := &t.figure.parts[i]
			if part.mesh != nil {
				if err := l.window.bindSceneSkinLight(&t.figure, i, world.SceneLight()); err != nil {
					return err
				}
				if err := l.bindSpatialMapFog(part, fog, fog.frame); err != nil {
					return err
				}
			}
		}
		report.CutContours += t.cutContours
		report.Drawn++
		report.RecoveredLeafQuads += t.recoveredLeafQuads
		report.Shapes += t.shaders
		report.Triangles += t.triangles
		report.Assets[a.Model.Path] = t.asset
		for _, x := range t.textures {
			report.Textures[x.Path] = x
		}
	}
	for a, t := range u.tiles {
		if !used[a] {
			t.figure.release(l.window, true)
			delete(u.tiles, a)
		}
	}
	return l.updateUnitCamera()
}

func leafQuadContour(data *nap.NIFTriShapeDataRaw, first, count int) (int, bool) {
	colors := data.VertexColors
	end := first + 4
	if first < 1 || end >= len(colors) {
		return 0, false
	}
	v := colors[first-1]
	n := int(v.X * 256)
	if n < 0 || n >= count || n >= 64 || colors[end].X != v.X {
		return 0, false
	}
	for _, c := range colors[first:end] {
		if c != (nap.NIFVec4{X: 1, Y: 1, Z: 1, W: 1}) {
			return 0, false
		}
	}
	var masks [2]int
	faces := 0
	for i := 0; i+2 < len(data.TriangleIndices); i += 3 {
		mask := 0
		for _, index := range data.TriangleIndices[i : i+3] {
			if k := int(index) - first; k >= 0 && k < 4 {
				mask |= 1 << k
			}
		}
		if mask == 0 {
			continue
		}
		if faces == 2 || bits.OnesCount(uint(mask)) != 3 {
			return 0, false
		}
		masks[faces] = mask
		faces++
	}
	return n, faces == 2 && masks[0] != masks[1]
}
