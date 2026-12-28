//go:build libgodot && linux && amd64 && cgo

package window

import (
	"cmp"
	"fmt"
	"image"
	"math"
	"slices"
	"strings"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

type YieldSymbolSample struct {
	Serial                 uint64
	At                     image.Point
	Point                  [3]float32
	Offset, Maximum        int
	Scale, Alpha, PlotSize float32
	Yields                 []terrain.YieldAmount
}
type YieldSymbolModelReport struct {
	Model    nap.AssetRef
	Textures []SceneTexture
}
type YieldSymbolReport struct {
	Visible, Images, Shapes int
	Models                  map[string]YieldSymbolModelReport
	Samples                 []YieldSymbolSample
}
type yieldModel struct {
	transformFiles    *[3]string
	transformTextures [3]SceneTexture
	rig               *nap.Rig
	source            nap.AssetRef
	path              string
	radius            float64
	textures          [][3]cachedTexture
}
type yieldActor struct {
	spatialFigure
	model       *yieldModel
	source      terrain.YieldSymbol
	distance    float32
	nativeDepth float64
}
type yieldImage struct {
	serial uint64
	slot   image.Point
}
type yieldScene struct {
	snapshot *terrain.Surface
	view     presentation.MapProjection
	rows     []terrain.YieldSymbol
	actors   map[yieldImage]*yieldActor
	models   map[int]*yieldModel
	report   *YieldSymbolReport
}

const yieldShader = `shader_type spatial;
render_mode unshaded,blend_mix,fog_disabled,depth_draw_never,depth_test_disabled,CULL;
uniform sampler2D albedo_tex:BASE_FILTER,BASE_WRAP;
uniform sampler2D symbol_map1:filter_linear_mipmap,repeat_disable;
uniform sampler2D symbol_map2:filter_linear_mipmap,repeat_disable;
uniform vec3 row_offset;
uniform float symbol_alpha;
varying vec2 uv0; varying vec2 uv1; varying vec2 uv2;
void vertex(){
    uv0=UV+vec2(0.0,row_offset.x);
    uv1=UV2+vec2(0.0,row_offset.y);
    uv2=CUSTOM0.xy+vec2(0.0,row_offset.z);
}
void fragment(){
    vec4 v=texture(albedo_tex,uv0);
    v=clamp(v+texture(symbol_map1,uv1),vec4(0.),vec4(1.));
    v=clamp(v+texture(symbol_map2,uv2),vec4(0.),vec4(1.));
    v.a=clamp(symbol_alpha*v.a,0.,1.);
    if(v.a<=0.)discard;
    ALBEDO=v.rgb;ALPHA=v.a;
}`

func yieldModelPath(count int) string {
	return fmt.Sprintf("Art/Interface/Symbols/Symbols_%d.nif", max(1, min(count, 3)))
}

func yieldOffset(value terrain.YieldAmount, maximum int, tex SceneTexture) (float32, error) {
	if maximum <= 0 || value.Type < 0 || value.Count < 0 || tex.Width == 0 || tex.Height == 0 {
		return 0, fmt.Errorf("invalid yield atlas descriptor %+v", value)
	}
	row := uint32(15)
	if value.Count != 0 {
		row = uint32(maximum)*uint32(value.Type) + uint32(value.Count) - 1
	}
	return float32(tex.Width*row) / float32(tex.Height), nil
}

func (l *Land) yieldModel(count int) (*yieldModel, error) {
	y := &l.units.yields
	count = max(1, min(count, 3))
	if m := y.models[count]; m != nil {
		return m, nil
	}
	path := yieldModelPath(count)
	rig, ref, e := nap.LoadRig(l.window.textures.catalog, path)
	if e != nil {
		return nil, e
	}
	m := &yieldModel{rig: rig, source: ref, path: path, transformFiles: rig.SymbolTextureSources()}
	pose := rig.Instance()
	eye := nap.NIFVec3{Z: 1}
	basis, e := nap.CameraRotation(eye, nap.NIFVec3{}, nap.NIFVec3{Y: 1})
	if e != nil {
		return nil, e
	}
	pose.Viewpoint, pose.CameraBasis = &eye, &basis
	if e = pose.Apply(nil); e != nil {
		return nil, e
	}
	m.textures = make([][3]cachedTexture, len(pose.Shapes))
	for i, sh := range pose.Shapes {
		if sh.Texturing == nil || len(sh.Texturing.Textures) < 3 || len(sh.TextureFiles) < 3 {
			return nil, fmt.Errorf("%s/%s lacks three SymbolShader stages", path, sh.Name)
		}
		for stage := range 3 {
			d := sh.Texturing.Textures[stage]
			if !d.Enabled || int(d.UVSet) >= len(sh.Data.UVSets) || len(sh.Data.UVSets[d.UVSet]) != len(sh.Positions) {
				return nil, fmt.Errorf("%s/%s stage %d lacks authored geometry UVs", path, sh.Name, stage)
			}
			tx, e := l.window.loadModelTexture(path, sh.TextureFiles[stage])
			if e != nil {
				return nil, e
			}
			m.textures[i][stage] = tx
		}
		for _, p := range sh.Positions {
			m.radius = max(m.radius, math.Sqrt(float64(p.X)*float64(p.X)+float64(p.Y)*float64(p.Y)+float64(p.Z)*float64(p.Z)))
		}
	}
	if y.models == nil {
		y.models = map[int]*yieldModel{}
	}
	y.models[count] = m
	return m, nil
}

func shaderForYield(sh *nap.RestShape, textures [3]cachedTexture) (string, error) {
	cull := "cull_front"
	if st := sh.Raster.Stencil; st != nil {
		if st.Enabled {
			return "", fmt.Errorf("symbol requires a stencil test")
		}
		switch st.DrawMode {
		case 0, 1:
		case 2:
			cull = "cull_back"
		case 3:
			cull = "cull_disabled"
		default:
			return "", fmt.Errorf("unknown symbol cull mode %d", st.DrawMode)
		}
	}
	base := sh.Texturing.Textures[0]
	filter, e := spatialFilter(base.Filter)
	if e != nil {
		return "", e
	}
	wrap := "repeat_enable"
	if base.Clamp == 0 {
		wrap = "repeat_disable"
	} else if base.Clamp != 3 {
		return "", fmt.Errorf("unsupported asymmetric symbol sampler %d", base.Clamp)
	}
	code := strings.NewReplacer("CULL", cull, "BASE_FILTER", filter, "BASE_WRAP", wrap).Replace(yieldShader)
	for i := 1; i < 3; i++ {
		name := fmt.Sprintf("symbol_map%d", i)
		code = spatialMips(code, textures[i], 2, name, name, "repeat_disable")
	}
	return code, nil
}

func (l *Land) newYieldActor(m *yieldModel, src terrain.YieldSymbol, point [3]float32) (a *yieldActor, err error) {
	a = &yieldActor{model: m, source: src}
	a.mesh = m.rig.Instance()
	a.src = UnitFigure{Point: point, Scale: src.Scale, PlotSize: src.PlotSize}
	if err = l.bindFigureCamera(&a.spatialFigure); err != nil {
		return nil, err
	}
	if err = a.mesh.Apply(nil); err != nil {
		return nil, err
	}
	a.parts = make([]spatialPart, len(a.mesh.Shapes))
	partial := a
	defer func() {
		if err != nil {
			partial.release(l.window, true)
		}
	}()
	s := scene{w: l.window}
	for i := range a.parts {
		sh := &a.mesh.Shapes[i]
		part := &a.parts[i]
		part.points = make([][3]float32, len(sh.Positions))
		convertPositions(a.src, sh, part.points, l)
		one := sh.Data.UVSets[sh.Texturing.Textures[1].UVSet]
		two := sh.Data.UVSets[sh.Texturing.Textures[2].UVSet]
		part.auxUV = make([][2]float32, len(one))

		part.normalSource = make([][3]float32, len(two))
		for j := range one {
			part.auxUV[j] = [2]float32{one[j].X, one[j].Y}
			part.normalSource[j] = [3]float32{two[j].X, two[j].Y, 0}
		}
		textures := m.textures[i]
		code, e := shaderForYield(sh, textures)
		if e != nil {
			return nil, e
		}
		part.renderLayer = mappedOverlayLayer
		if e = l.createSpatialPart(sh, part, textures[0], code, 0); e != nil {
			return nil, e
		}
		for stage := 1; stage < 3; stage++ {
			if e = bindSpatialTexture(part, fmt.Sprintf("symbol_map%d", stage), textures[stage]); e != nil {
				return nil, e
			}
		}
		s.set(part.material, "set_render_priority", 2*29)
		s.set(part.node, "set_sorting_use_aabb_center", false)
	}
	if s.err != nil {
		return nil, s.err
	}
	if err = l.placeFigure(&a.spatialFigure); err != nil {
		return nil, err
	}
	return a, nil
}

func yieldAlpha(alpha float32) (float64, error) {
	factor := float64(alpha) * 255
	if math.IsNaN(factor) || factor < math.MinInt32 || factor > math.MaxInt32 {
		return 0, fmt.Errorf("invalid SymbolShader texture factor %g", alpha)
	}
	return float64(uint8(int32(factor))) / 255, nil
}

func (l *Land) applyYieldValues(a *yieldActor, src terrain.YieldSymbol) error {
	alpha, err := yieldAlpha(src.Alpha)
	if err != nil {
		return err
	}
	var offset [3]float32
	if sources := a.model.transformFiles; sources != nil {
		for j := 0; j < min(3, len(src.Yields)); j++ {
			info := &a.model.transformTextures[j]
			if info.Width == 0 {
				if sources[j] == "" {
					return fmt.Errorf("%s: first local texturing property lacks source stage %d", a.model.path, j)
				}
				tx, e := l.window.loadModelTexture(a.model.path, sources[j])
				if e != nil {
					return e
				}
				*info = tx.info
			}
			v, e := yieldOffset(src.Yields[j], src.Maximum, *info)
			if e != nil {
				return e
			}
			offset[j] = v
		}
	}
	s := scene{w: l.window}
	for i := range a.parts {
		s.set(a.parts[i].material, "set_shader_parameter", "row_offset", vec3{offset[0], offset[1], offset[2]})
		s.set(a.parts[i].material, "set_shader_parameter", "symbol_alpha", alpha)
	}
	return s.err
}

func sameYieldView(a, b presentation.MapProjection) bool {
	if a.Perspective != nil && b.Perspective != nil {
		if a.Perspective != b.Perspective && *a.Perspective != *b.Perspective {
			return false
		}
		a.Perspective, b.Perspective = nil, nil

		a.EyeHeight, b.EyeHeight = 0, 0
	}
	return a == b
}

func (l *Land) drawYieldSymbols(world *terrain.Surface) error {
	if l.capture != nil || world == nil {
		return nil
	}
	if l.units == nil {
		if len(world.YieldSymbols()) == 0 {
			return nil
		}
		if err := l.unitViewport(l.viewport[0], l.viewport[1]); err != nil {
			return err
		}
	}
	y := &l.units.yields
	view := l.MapProjection()
	sourceChanged := !world.SameYieldSymbols(y.snapshot)
	viewChanged := !sameYieldView(y.view, view)
	if !sourceChanged && !viewChanged {
		l.report.YieldSymbols = y.report
		return nil
	}

	y.snapshot = nil
	if sourceChanged {
		y.rows = world.YieldSymbols()
	}
	if len(y.rows) == 0 {
		for _, a := range y.actors {
			a.release(l.window, true)
		}
		clear(y.actors)
		y.snapshot, y.view, y.report = world, view, nil
		l.report.YieldSymbols = nil
		return nil
	}
	if y.actors == nil {
		y.actors = map[yieldImage]*yieldActor{}
	}
	images := []terrain.CameraImage{{}}
	if view.Perspective != nil {
		h, _ := world.LightingSource()
		if h == nil {
			return fmt.Errorf("yield camera has no landscape")
		}
		var e error
		images, e = h.CameraImages(*view.Perspective, l.CameraTargetXY(h.PlotSize()))
		if e != nil {
			return e
		}
	}
	report := &YieldSymbolReport{Visible: len(y.rows), Models: map[string]YieldSymbolModelReport{}}
	seen := map[yieldImage]bool{}
	for _, src := range y.rows {
		if src.PlotSize <= 0 || math.IsNaN(float64(src.Scale)) || math.IsInf(float64(src.Scale), 0) {
			return fmt.Errorf("invalid geometry for yield symbol %d", src.Serial)
		}
		src.Scale = float32(math.Abs(float64(src.Scale)))
		if len(report.Samples) < 6 {
			report.Samples = append(report.Samples, YieldSymbolSample{Serial: src.Serial, At: src.At, Point: src.Point, Offset: src.Offset, Maximum: src.Maximum, Scale: src.Scale, Alpha: src.Alpha, PlotSize: src.PlotSize, Yields: slices.Clone(src.Yields)})
		}
		if src.Scale == 0 {
			continue
		}
		m, e := l.yieldModel(len(src.Yields))
		if e != nil {
			return e
		}
		if _, ok := report.Models[m.path]; !ok {
			r := YieldSymbolModelReport{Model: m.source}
			for _, textures := range m.textures {
				for _, tx := range textures {
					r.Textures = append(r.Textures, tx.info)
				}
			}
			report.Models[m.path] = r
		}
		for _, im := range images {
			point := src.Point
			if view.Perspective != nil {
				radius := m.radius * float64(src.Scale)
				plot := float64(src.PlotSize)
				bounds := im.Frame.TerrainAnchors(image.Pt(l.report.Width, l.report.Height), plot, float64(src.Point[2])-radius, float64(src.Point[2])+radius)
				if bounds.Empty() {
					continue
				}
				bounds = bounds.Inset(-int(math.Ceil(radius / plot)))
				if !src.At.In(bounds) {
					continue
				}
				shift := cameraImageShift(*view.Perspective, im.Frame, plot)
				point[0] += shift.X * src.PlotSize
				point[1] -= shift.Z * src.PlotSize
			}
			key := yieldImage{src.Serial, im.Slot}
			if seen[key] {
				return fmt.Errorf("duplicate SDK yield serial %d", src.Serial)
			}
			seen[key] = true
			a := y.actors[key]
			fresh := a == nil || a.model != m
			if fresh {
				next, e := l.newYieldActor(m, src, point)
				if e != nil {
					return e
				}
				if e = l.applyYieldValues(next, src); e != nil {
					next.release(l.window, true)
					return e
				}

				if a != nil {
					a.release(l.window, true)
				}
				a = next
				y.actors[key] = a
			} else {
				if a.src.Point != point || a.src.Scale != src.Scale || a.src.PlotSize != src.PlotSize || viewChanged {
					previous := a.src
					a.src = UnitFigure{Point: point, Scale: src.Scale, PlotSize: src.PlotSize}
					e = l.bindFigureCamera(&a.spatialFigure)
					if e == nil {
						e = l.advanceSpatialFigure(&a.spatialFigure, 0)
					}
					if e == nil {
						e = l.placeFigure(&a.spatialFigure)
					}
					if e != nil {
						a.src = previous
						return e
					}
				}
				if src.Alpha != a.source.Alpha || src.Maximum != a.source.Maximum || !slices.Equal(src.Yields, a.source.Yields) {
					if e = l.applyYieldValues(a, src); e != nil {
						return e
					}
				}
			}
			a.source = src
			eye := view.CameraEye(src.PlotSize)
			dx := float64(point[0]) - float64(eye[0])
			dy := float64(point[1]) - float64(eye[1])
			dz := float64(point[2]) - float64(eye[2])
			norm2 := (dz*dz + dy*dy) + dx*dx

			a.distance = float32(norm2)
			a.nativeDepth = math.Sqrt(norm2) / float64(src.PlotSize)
			if view.Perspective == nil {
				a.nativeDepth = float64(eye[2]-point[2]) / float64(src.PlotSize)
			}
			report.Images++
			report.Shapes += len(a.parts)
		}
	}
	order := make([]*yieldActor, 0, len(seen))
	for key, a := range y.actors {
		if !seen[key] {
			a.release(l.window, true)
			delete(y.actors, key)
		} else {
			order = append(order, a)
		}
	}
	slices.SortFunc(order, func(a, b *yieldActor) int {
		if k := cmp.Compare(a.source.Offset, b.source.Offset); k != 0 {
			return k
		}
		if k := cmp.Compare(b.distance, a.distance); k != 0 {
			return k
		}
		return cmp.Compare(a.source.Serial, b.source.Serial)
	})
	s := scene{w: l.window}

	for rank, a := range order {
		for _, p := range a.parts {
			s.set(p.node, "set_sorting_offset", a.nativeDepth+float64(rank))
		}
	}
	if s.err != nil {
		return s.err
	}
	y.snapshot, y.view, y.report = world, view, report
	l.report.YieldSymbols = report
	return nil
}
