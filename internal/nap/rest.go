package nap

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

type affine struct {
	uniform float64
	basis   [9]float64
	t       [3]float64
}

func matrix(v *NIFTransformRaw) affine {
	m := affine{uniform: float64(v.Scale), t: [3]float64{float64(v.Translation.X), float64(v.Translation.Y), float64(v.Translation.Z)}}
	for i, x := range v.Rotation {
		m.basis[i] = float64(x) * float64(v.Scale)
	}
	return m
}
func (m affine) apply(v [3]float64) (out [3]float64) {

	out[0] = ((m.t[0] + m.basis[0]*v[0]) + m.basis[1]*v[1]) + m.basis[2]*v[2]
	out[1] = ((m.t[1] + m.basis[3]*v[0]) + m.basis[4]*v[1]) + m.basis[5]*v[2]
	out[2] = ((m.t[2] + m.basis[6]*v[0]) + m.basis[7]*v[1]) + m.basis[8]*v[2]

	if math.IsNaN(out[0]) || math.IsNaN(out[1]) || math.IsNaN(out[2]) {
		out = m.t
		for r := range 3 {
			for c := range 3 {
				out[r] += m.basis[r*3+c] * v[c]
			}
		}
	}
	return out
}
func (m affine) compose(b affine) (o affine) {
	o.uniform = m.uniform * b.uniform
	o.t = m.apply(b.t)
	for r := range 3 {
		for c := range 3 {
			for k := range 3 {
				o.basis[3*r+c] += m.basis[3*r+k] * b.basis[3*k+c]
			}
		}
	}
	return o
}
func (m affine) adjugate() ([9]float64, float64) {
	a := m.basis
	b := [9]float64{a[4]*a[8] - a[5]*a[7], a[2]*a[7] - a[1]*a[8], a[1]*a[5] - a[2]*a[4],
		a[5]*a[6] - a[3]*a[8], a[0]*a[8] - a[2]*a[6], a[2]*a[3] - a[0]*a[5],
		a[3]*a[7] - a[4]*a[6], a[1]*a[6] - a[0]*a[7], a[0]*a[4] - a[1]*a[3]}
	return b, a[0]*b[0] + a[1]*b[3] + a[2]*b[6]
}

func (m affine) inverse() (affine, error) {
	b, det := m.adjugate()
	if det == 0 || math.IsNaN(det) || math.IsInf(det, 0) {
		return affine{}, errors.New("singular NIF skeleton root transform")
	}
	for i := range b {
		b[i] /= det
	}
	inv := affine{uniform: 1 / m.uniform, basis: b}
	inv.t = inv.apply([3]float64{-m.t[0], -m.t[1], -m.t[2]})
	return inv, nil
}

type sceneObject struct {
	order  int
	world  affine
	parent int
	hidden bool
	props  map[string]int32
}

type ShapeCoordinates uint8

const (
	ShapeWorldSpace ShapeCoordinates = iota
	ShapeModelLocal
)

type RestShape struct {
	Coordinates             ShapeCoordinates
	localDepthProperties    int
	currentData             *CurrentGeometryData
	currentShader           *CurrentGeometryShader
	currentShaderState      *currentShaderState
	unitMaterial            currentUnitPropertyRef
	currentFog              currentFogPropertyBinding
	LocalTranslation        NIFVec3
	materialID, texturingID int32
	Object                  uint32
	Name, Shader, SkinIssue string
	ShaderImplementation    int32
	Hidden                  bool
	sortOff                 bool
	Positions, Normals      []NIFVec3
	Data                    NIFTriShapeDataRaw
	Texturing               *NIFTexturingPropertyRaw
	TextureFiles            []string
	Material                *NIFMaterialPropertyRaw
	Alpha                   *NIFAlphaPropertyRaw
	Specular                *NIFSpecularPropertyRaw
	Raster                  InlineRaster
	Bones                   int
}

func (r *NIFRecordRange) ApplyLocalProperties(records []NIFRecordRange, props map[string]int32) error {
	for i := len(r.References) - 1; i >= 0; i-- {
		ref := r.References[i]
		if ref.Value < 0 || !strings.HasPrefix(ref.Role, "property[") {
			continue
		}
		if int(ref.Value) >= len(records) {
			return fmt.Errorf("object %d property outside record table", r.Index)
		}
		props[records[ref.Value].Type] = ref.Value
	}
	return nil
}

func sourceGraph(records []NIFRecordRange) ([]sceneObject, error) {
	return sourceGraphWithLinks(records, false)
}

func sourceGraphWithLinks(records []NIFRecordRange, sourceLinkOrder bool) ([]sceneObject, error) {
	objects := make([]sceneObject, len(records))
	for i := range objects {
		objects[i].parent = -1
	}
	for i, r := range records {
		for _, ref := range r.References {
			if !strings.HasPrefix(ref.Role, "child[") || ref.Value < 0 {
				continue
			}
			child := int(ref.Value)
			if child >= len(records) || records[child].Local == nil {
				return nil, errors.New("invalid NIF scene child")
			}
			if old := objects[child].parent; old != -1 && old != i && !sourceLinkOrder {
				return nil, errors.New("NIF object has multiple scene parents")
			}
			objects[child].parent = i
		}
	}

	rank := 0
	marks := make([]byte, len(records))
	var chain []int
	for i, r := range records {
		if r.Local == nil || marks[i] == 2 {
			continue
		}
		chain = chain[:0]
		for at := i; at >= 0 && marks[at] != 2; at = objects[at].parent {
			if marks[at] == 1 {
				return nil, errors.New("NIF scene hierarchy cycle")
			}
			marks[at] = 1
			chain = append(chain, at)
		}
		for j := len(chain) - 1; j >= 0; j-- {
			at := chain[j]
			r := records[at]
			o := &objects[at]
			o.order = rank
			rank++
			o.world = matrix(r.Local)
			o.hidden = r.Flags&1 != 0
			o.props = map[string]int32{}
			if o.parent >= 0 {
				p := objects[o.parent]
				o.world = p.world.compose(o.world)
				o.hidden = o.hidden || p.hidden
				for k, v := range p.props {
					o.props[k] = v
				}
			}
			if err := r.ApplyLocalProperties(records, o.props); err != nil {
				return nil, err
			}
			marks[at] = 2
		}
	}
	return objects, nil
}
func point(v NIFVec3) [3]float64 { return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)} }
func vertex(v [3]float64) (NIFVec3, error) {
	for _, x := range v {
		if math.IsInf(x, 0) || math.IsNaN(x) || math.Abs(x) > math.MaxFloat32 {
			return NIFVec3{}, errors.New("nonfinite NIF pose vertex")
		}
	}
	return NIFVec3{float32(v[0]), float32(v[1]), float32(v[2])}, nil
}

func (m *Geometry) RestShapes(data []byte) ([]RestShape, error) {
	sample, err := m.restPose(data)
	if err != nil {
		return nil, err
	}
	return sample.Shapes, nil
}

func (m *Geometry) restPose(data []byte) (*Pose, error) {
	rig, e := m.prepareRig(data)
	if e != nil {
		return nil, e
	}
	sample := rig.Instance()
	if e = sample.Apply(nil); e != nil {
		return nil, e
	}
	return sample, nil
}

type poseSkin struct {
	weightsValidated bool
	indexed          *indexedSkinPartition
	instance         NIFSkinInstanceRaw
	data             NIFSkinDataRaw
}
type Rig struct {
	plotLayout *plotRecordLayout
	sourcePath string
	sourceData []byte
	billboards bool
	geometry   *Geometry
	graph      []sceneObject
	order      []int
	shapes     []RestShape
	skins      []*poseSkin
}

type ModelMap struct {
	Index  int32
	Source *NIFSourceTexture
	Pixels *NIFPixelData
}

func (r *Rig) ModelMap(index int32) (ModelMap, error) {
	records := r.geometry.Walk.Records
	if index < 0 || int(index) >= len(records) || records[index].Source == nil || records[index].Source.Texture == nil {
		return ModelMap{}, fmt.Errorf("invalid NiSourceTexture reference %d", index)
	}
	source := records[index].Source.Texture
	m := ModelMap{Index: index, Source: source}
	if source.External {
		if source.File == "" {
			return ModelMap{}, fmt.Errorf("NiSourceTexture %d has no external path", index)
		}
		return m, nil
	}
	id := source.PixelData
	if id < 0 || int(id) >= len(records) || records[id].Source == nil || records[id].Source.PixelData == nil {
		return ModelMap{}, fmt.Errorf("NiSourceTexture %d has invalid pixel data reference %d", index, id)
	}
	m.Pixels = records[id].Source.PixelData
	return m, nil
}

func (r *Rig) EmbeddedTexture(index int32) (*NIFSourceTexture, *NIFPixelData, error) {
	m, err := r.ModelMap(index)
	if err != nil {
		return nil, nil, err
	}
	if m.Source.External {
		return nil, nil, fmt.Errorf("NiSourceTexture %d is external", index)
	}
	return m.Source, m.Pixels, nil
}

type PoseNode struct {
	Local  NIFTransformRaw
	Hidden bool
}
type modelPlacement struct {
	zeroOrigin       bool
	root, parentRoot int
	parent           *Pose
	frame            *NIFTransformRaw
	scale            float32
}
type Pose struct {
	current              *currentPose
	ordinarySkinCPU      *SkinCPUProjection
	animationSource      *Rig
	plotCutHidden        map[int]bool
	PlotNodeTranslations PlotNodeTranslations
	placement            *modelPlacement

	Viewpoint         *NIFVec3
	CameraBasis       *NIFMatrix3Raw
	rootScale         float32
	ordinarySkinReady bool
	scales            []float32
	palette           []affine
	textures          map[int32]*NIFTexturingPropertyRaw
	materials         map[int32]*NIFMaterialPropertyRaw
	rig               *Rig
	world             []affine
	hidden            []bool
	Shapes            []RestShape
	accum             [][3]float64
}

func (r *RestShape) BindSurface(data []byte, header NIFContainerHeader, records []NIFRecordRange, props map[string]int32) error {
	for _, kind := range []string{"NiTexturingProperty", "NiMaterialProperty", "NiAlphaProperty", "NiSpecularProperty"} {
		index, ok := props[kind]
		if !ok {
			continue
		}
		p, err := DecodeNIFPropertyRaw(data, header, records[index])
		if err != nil {
			return err
		}
		switch kind {
		case "NiSpecularProperty":
			r.Specular = p.Specular
		case "NiMaterialProperty":
			r.Material = p.Material
			r.materialID = index
		case "NiAlphaProperty":
			r.Alpha = p.Alpha.deviceAlpha()
		case "NiTexturingProperty":
			r.Texturing = p.Texturing
			r.texturingID = index
			r.TextureFiles = make([]string, len(p.Texturing.Textures))
			for slot, tex := range p.Texturing.Textures {
				if !tex.Enabled {
					continue
				}

				if tex.SourceTexture == -1 {
					continue
				}
				if tex.SourceTexture < 0 || int(tex.SourceTexture) >= len(records) || records[tex.SourceTexture].Type != "NiSourceTexture" {
					return fmt.Errorf("texture slot %d lacks a source", slot)
				}
				r.TextureFiles[slot] = records[tex.SourceTexture].ExternalTexture
			}
		}
	}
	return nil
}

func (m *Geometry) prepareRig(data []byte) (*Rig, error) {
	return m.prepareRigWithLinks(data, false)
}

func (m *Geometry) prepareSourceRig(data []byte) (*Rig, error) {
	return m.prepareRigWithLinks(data, true)
}

func (m *Geometry) prepareRigWithLinks(data []byte, sourceLinkOrder bool) (*Rig, error) {
	records := m.Walk.Records
	objects, err := sourceGraphWithLinks(records, sourceLinkOrder)
	if err != nil {
		return nil, err
	}
	rig := &Rig{sourceData: data, geometry: m, graph: objects, order: make([]int, len(records))}
	count := 0
	for i, r := range records {
		if r.Local == nil {
			continue
		}
		rig.billboards = rig.billboards || r.BillboardMode != nil
		rig.order[objects[i].order] = i
		count++
	}
	rig.order = rig.order[:count]
	var root int32
	if len(m.Walk.Roots) != 0 {
		root = m.Walk.Roots[0].Value
	}
	attached := attachedAVs(records, root)
	var shapes []RestShape
	for _, s := range m.Shapes {
		node := objects[s.Object]
		src := records[s.Object]
		if src.Local == nil {
			return nil, fmt.Errorf("shape %d has no object transform", s.Object)
		}
		r := RestShape{LocalTranslation: src.Local.Translation, Object: s.Object, Name: s.Name, Hidden: node.hidden, Shader: src.Shader, ShaderImplementation: src.MaterialExtra, Data: s.Data}
		if err := r.BindSurface(data, m.Header, records, node.props); err != nil {
			return nil, err
		}
		r.Raster, err = EffectiveRaster(data, m.Header, records, node.props)
		if err != nil {
			return nil, err
		}
		for up := node.parent; up >= 0; up = objects[up].parent {
			if mode := records[up].SortMode; mode != nil {
				r.sortOff = *mode == 1
			}
		}
		if r.sortOff {
			r.Alpha = r.Alpha.withoutSorter()
		}

		var skin int32 = -1
		for _, ref := range src.References {
			if ref.Role == "skin-instance" {
				skin = ref.Value
				break
			}
		}
		var source *poseSkin
		if skin >= 0 {
			instance, err := DecodeNIFSkinInstanceRaw(data, m.Header, records[skin])
			if err != nil {
				return nil, err
			}
			if instance.SkeletonRoot < 0 || records[instance.SkeletonRoot].Local == nil || instance.Data < 0 {
				const issue = "skin has no authored root or skin data"
				if attached[s.Object] {
					return nil, errors.New(issue)
				}

				r.SkinIssue = issue
				rig.skins, shapes = append(rig.skins, nil), append(shapes, r)
				continue
			}
			sk, err := DecodeNIFSkinDataRaw(data, m.Header, records[instance.Data])
			if err != nil {
				return nil, err
			}
			if len(sk.Bones) != len(instance.Bones) || !sk.HasVertexWeights {
				return nil, errors.New("software skin requires matched bones and authored vertex weights")
			}

			for i, b := range sk.Bones {
				id := instance.Bones[i]
				if id < 0 || records[id].Local == nil {
					return nil, errors.New("weighted bone is absent from scene graph")
				}
				for _, w := range b.Weights {
					if int(w.Vertex) >= len(s.Data.Vertices) {
						return nil, errors.New("skin references missing vertex")
					}
				}
			}
			source = &poseSkin{instance: instance, data: sk}
			switch r.Shader {
			case "TCiv4SkinningNoTColorFOW", "TCiv4Skinning", "TCiv4SkinningNoTeamColor":
				source.indexed, err = plotPartition(data, m, instance, &r)
				if err != nil {
					if r.Shader == "TCiv4SkinningNoTColorFOW" {
						return nil, err
					}

					r.SkinIssue = err.Error()
				}
			}
			r.Bones = len(sk.Bones)
		}
		rig.skins = append(rig.skins, source)
		shapes = append(shapes, r)
	}
	rig.shapes = shapes
	return rig, nil
}

func (p *Pose) RequiresCamera() bool { return p.rig.billboards }

func (r *Rig) Instance() *Pose { return r.instance(true) }

func (r *Rig) instance(cpuBuffers bool) *Pose {
	return r.instanceWithStorage(cpuBuffers, make([]affine, len(r.graph)), make([]bool, len(r.graph)), nil)
}

func (r *Rig) instanceWithStorage(cpuBuffers bool, world []affine, hidden []bool, shapes []RestShape) *Pose {
	if len(r.shapes) == 0 {
		shapes = nil
	}
	p := &Pose{materials: make(map[int32]*NIFMaterialPropertyRaw), rig: r, world: world, hidden: hidden, Shapes: append(shapes[:0], r.shapes...)}
	maxVerts := 0
	for i := range p.Shapes {
		shape := &p.Shapes[i]
		if shape.Material != nil {
			if p.materials[shape.materialID] == nil {
				v := *shape.Material
				p.materials[shape.materialID] = &v
			}
			shape.Material = p.materials[shape.materialID]
		}
		if !cpuBuffers {
			shape.Positions, shape.Normals = nil, nil
			continue
		}
		n := len(p.Shapes[i].Data.Vertices)
		p.Shapes[i].Positions = make([]NIFVec3, n)
		if skin := r.skins[i]; skin != nil && skin.indexed != nil {
			p.Shapes[i].Normals = make([]NIFVec3, n)
			if len(p.palette) < len(skin.data.Bones) {
				p.palette = make([]affine, len(skin.data.Bones))
			}
		}
		maxVerts = max(maxVerts, n)
	}
	if cpuBuffers {
		p.accum = make([][3]float64, maxVerts)
	}
	return p
}

func (p *Pose) EnableRigidNormals(outerScale float32) {
	p.ordinarySkinReady = false
	p.scales = make([]float32, len(p.world))
	p.rootScale = outerScale
	for i := range p.Shapes {
		sh := &p.Shapes[i]
		if p.rig.skins[i] == nil && len(sh.Data.Normals) == len(sh.Positions) {
			sh.Normals = make([]NIFVec3, len(sh.Positions))
		}
	}
}

func (p *Pose) PlaceModel(parent *Pose, scale float32) error {
	return p.placeModel(parent, scale, CurrentSourceCallerDefault)
}

func (p *Pose) placeModel(parent *Pose, scale float32, parentCaller CurrentSourceCaller) error {
	root := func(m *Pose) (int, error) {
		roots := m.rig.geometry.Walk.Roots
		if len(roots) != 1 || roots[0].Value < 0 {
			return 0, errors.New("placed model requires a single scene root")
		}
		n := int(roots[0].Value)
		if m.rig.geometry.Walk.Records[n].Local == nil {
			return 0, errors.New("placed model root lacks a transform")
		}
		return n, nil
	}
	n, e := root(p)
	if e != nil {
		return e
	}
	if !finite32(scale) || scale <= 0 {
		return errors.New("invalid placed model scale")
	}
	v := &modelPlacement{root: n, scale: scale, parent: parent}
	if parent != nil {
		for a := parent; a != nil; {
			if a == p {
				return errors.New("cyclic model attachment")
			}
			if a.placement == nil {
				break
			}
			a = a.placement.parent
		}
		if parentCaller == CurrentSourceCallerDefault {
			v.parentRoot, e = root(parent)
		} else {
			v.parentRoot, e = parentCaller.selectRootRecord(parent.rig)
			if e == nil && parent.rig.geometry.Walk.Records[v.parentRoot].Local == nil {
				e = errors.New("placed model parent root lacks a transform")
			}
		}
		if e != nil {
			return e
		}
	}
	p.placement = v
	return nil
}

func (p *Pose) Apply(overrides map[int]PoseNode) error {
	if p != nil && p.current != nil && p.current.rawShaderDraw {
		return errors.New("raw shader draw view cannot enter CPU shape projection")
	}
	if err := p.applyGraph(overrides); err != nil {
		return err
	}
	for index := range p.Shapes {
		if err := p.materializeShape(index); err != nil {
			return err
		}
	}
	p.ordinarySkinReady = p.ordinarySkinCPU != nil
	return nil
}

func (p *Pose) applyGraph(overrides map[int]PoseNode) error {
	return p.applyGraphOrder(overrides, p.rig.order)
}

func (p *Pose) applyGraphOrder(overrides map[int]PoseNode, order []int) error {
	p.ordinarySkinReady = false
	r := p.rig
	if p.current != nil {
		if err := p.currentOverrides(overrides); err != nil {
			return err
		}
	} else {
		for _, i := range order {
			record := &r.geometry.Walk.Records[i]
			local, hidden := record.Local, p.avHidden(i, record.Flags)
			if v, ok := overrides[i]; ok {
				local = &v.Local
				hidden = v.Hidden
			}
			if p.PlotNodeTranslations != nil {
				if t, ok := p.PlotNodeTranslations[i]; ok {
					aligned := *local
					aligned.Translation = t
					local = &aligned
				}
			}
			var enclosing *modelPlacement
			if v := p.placement; v != nil && i == v.root {
				placed := *local
				placed.Scale = v.scale
				if v.zeroOrigin {
					placed.Translation = NIFVec3{}
				}
				local = &placed
				enclosing = v
			}
			world := matrix(local)
			if enclosing != nil && enclosing.frame != nil {
				world = matrix(enclosing.frame).compose(world)
			}
			if enclosing != nil && enclosing.parent != nil {
				parent := enclosing.parent
				world = parent.world[enclosing.parentRoot].compose(world)
				hidden = hidden || parent.hidden[enclosing.parentRoot]
			}
			if p.scales != nil {
				parentScale := p.rootScale
				if parent := r.graph[i].parent; parent >= 0 {
					parentScale = p.scales[parent]
				}
				p.scales[i] = parentScale * local.Scale
			}
			if parent := r.graph[i].parent; parent >= 0 {
				world = p.world[parent].compose(world)
				hidden = hidden || p.hidden[parent]
			}
			var err error
			world, err = p.faceBillboard(record, world)
			if err != nil {
				return err
			}
			p.world[i], p.hidden[i] = world, hidden
		}
	}
	return nil
}

func (p *Pose) sourceShapeData(index int) NIFTriShapeDataRaw {
	if data := p.Shapes[index].currentData; data != nil {
		return data.drawData()
	}
	return p.rig.shapes[index].Data
}

func (p *Pose) materializeShape(index int) error {
	r := p.rig
	shape := &p.Shapes[index]
	shape.Data = p.sourceShapeData(index)
	world := p.world[shape.Object]
	shape.Hidden = p.hidden[shape.Object]
	if p.current != nil && p.current.skinCPU != nil {
		return p.materializeSkinCPU(index)
	}
	if p.current != nil && p.current.litSkins != nil {
		if profile := p.current.litSkins[index]; profile != nil {
			state := p.current.skins[index].state
			if state == nil || r.skins[index] == nil || r.skins[index].indexed != nil {
				return errors.New("lit CURRENT surface changed its software Skin binding")
			}
			if err := materializeSkinCPUOperands(profile, state, shape); err != nil {
				return err
			}

			for i, v := range shape.Positions {
				out, err := vertex(world.apply(point(v)))
				if err != nil {
					return err
				}
				shape.Positions[i] = out
			}
			return nil
		}
	}
	if skin := r.skins[index]; p.ordinarySkinCPU != nil && skin != nil && skin.indexed == nil {
		return p.materializeOrdinarySkinCPU(skin, shape, world)
	}
	return p.materializeGeometry(index, world)
}

func (p *Pose) materializeGeometry(index int, world affine) error {
	r := p.rig
	shape := &p.Shapes[index]
	var indexed []weightedVertex
	if skin := r.skins[index]; skin != nil && skin.indexed != nil {
		var err error
		indexed, shape.Data, err = partitionDrawVertices(*skin.indexed.source, skin.indexed.boneCount, shape.Data)
		if err != nil {
			return err
		}
	}

	n := len(shape.Data.Vertices)
	if len(shape.Positions) != n {
		shape.Positions = make([]NIFVec3, n)
	}
	if indexed != nil || len(shape.Normals) != 0 {
		if len(shape.Normals) != n {
			shape.Normals = make([]NIFVec3, n)
		}
	}
	if len(p.accum) < n {
		p.accum = make([][3]float64, n)
	}
	positions := p.accum[:n]
	clear(positions)
	if skin := r.skins[index]; skin == nil {
		if len(shape.Normals) != 0 {
			if err := p.writeWorldNormals(shape.Object, world, shape.Data.Normals, shape.Normals); err != nil {
				return err
			}
		}
		for i, v := range shape.Data.Vertices {
			positions[i] = point(v)
		}
	} else {
		if skin.indexed != nil {
			if err := p.indexedPose(skin, shape, world, positions, indexed); err != nil {
				return err
			}
			for i, v := range positions {
				pos, err := vertex(v)
				if err != nil {
					return err
				}
				shape.Positions[i] = pos
			}
			return nil
		}
		inverse, err := p.world[skin.instance.SkeletonRoot].inverse()
		if err != nil {
			return err
		}
		relative := matrix(&skin.data.Transform).compose(inverse)
		if p.current != nil {
			state := p.current.skins[index].state
			if state == nil {
				return errors.New("CURRENT legacy Skin view lacks its physical state")
			}

			if err := observeCurrentSkinWeights(state, skin, len(shape.Data.Vertices)); err != nil {
				return err
			}
		}
		for i, bone := range skin.data.Bones {
			m := relative.compose(p.world[skin.instance.Bones[i]]).compose(matrix(&bone.Transform))
			for _, w := range bone.Weights {
				v := m.apply(point(shape.Data.Vertices[w.Vertex]))
				for k := range 3 {
					positions[w.Vertex][k] += float64(float32(v[k])) * float64(w.Weight)
				}
			}
		}
	}
	for i, v := range positions {
		out, err := vertex(world.apply(v))
		if err != nil {
			return err
		}
		shape.Positions[i] = out
	}
	return nil
}

func (p *Pose) faceBillboard(record *NIFRecordRange, world affine) (affine, error) {
	if mode := record.BillboardMode; mode != nil {
		facing := *mode & 7
		switch facing {
		case 0, 2:
			if p.CameraBasis == nil {
				return world, fmt.Errorf("billboard %q mode %d needs the scene camera rotation", record.Name, facing)
			}
			world = faceCamera(world, world.uniform, *p.CameraBasis, facing == 0)
		case 3, 4:
			if p.Viewpoint == nil || p.CameraBasis == nil {
				return world, fmt.Errorf("billboard %q mode %d needs the eye and camera rotation", record.Name, facing)
			}
			world = faceEye(world, *p.Viewpoint, *p.CameraBasis, facing == 3)
		case 1:
			if p.Viewpoint == nil {
				return world, fmt.Errorf("billboard %q mode %d needs the scene camera eye", record.Name, facing)
			}
			inv, err := world.inverse()
			if err != nil {
				return world, err
			}
			local := inv.apply(point(*p.Viewpoint))
			x, z := float32(local[0]), float32(local[2])
			length := float32(math.Sqrt(float64(x*x + z*z)))
			if !finite32(length) || length < math.Float32frombits(0x2b8cbccc) {
				return world, errors.New("degenerate billboard camera direction")
			}
			reciprocal := 1 / length
			a, b := float64(x*reciprocal), float64(z*reciprocal)
			world = world.compose(affine{uniform: 1, basis: [9]float64{b, 0, a, 0, 1, 0, -a, 0, b}})
		default:
			return world, fmt.Errorf("billboard %q has unsupported facing mode %d (flags %#x)", record.Name, facing, *mode)
		}
	}
	return world, nil
}
