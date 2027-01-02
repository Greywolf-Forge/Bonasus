// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"

	"bonasusx5/internal/lsystem"
)

type CurrentView struct{ Import, Root, Space int }
type currentPose struct {
	cull             CurrentCullProjection
	cullBound        CurrentCullProjection
	rawShaderDraw    bool
	drawObject       int
	singleObject     bool
	drawPath         []bool
	skinCPU          *SkinCPUProjection
	litSkins         map[int]*SkinCPUProjection
	tree             *CurrentTree
	space, root      int
	importIndex      int
	correction       []affine
	corrected        []bool
	objects          int
	skins            []currentSkinPose
	external         []currentSkinAVRef
	externalIndex    map[currentSkinAVRef]int
	unitTextureFiles [][]string
}

func (i *CurrentImport) View(root, space int) (CurrentView, error) {
	if root < 0 {
		root = i.root
	}
	var err error
	root, err = i.tree.currentDrawRoot(root)
	if err != nil || space >= 0 && !i.tree.valid(space) {
		return CurrentView{}, errors.New("invalid CURRENT view root or frame")
	}
	for index, origin := range i.tree.imports {
		if origin == i {
			return CurrentView{Import: index, Root: root, Space: space}, nil
		}
	}
	return CurrentView{}, errors.New("CURRENT view has no owning import")
}

func (s *CurrentTree) Instance(view CurrentView) (*Pose, error) {
	return s.instance(view, nil, false)
}

func (s *CurrentTree) InstanceWithSkinCPU(view CurrentView, profile *SkinCPUProjection) (*Pose, error) {
	if profile == nil || !profile.ready {
		return nil, errors.New("software Skin view requires its initialized renderer profile")
	}
	return s.instance(view, profile, false)
}

func (s *CurrentTree) InstanceForShaderDraw(view CurrentView) (*Pose, error) {
	return s.instance(view, nil, true)
}

func (s *CurrentTree) InstanceForCullDraw(view CurrentView, projection CurrentCullProjection) (*Pose, error) {
	if err := projection.validateView(s, view); err != nil {
		return nil, err
	}
	return s.instanceDraw(view, nil, true, -1, nil, projection)
}

func (p *Pose) BindCullDrawOccurrence(index int) error {
	if p == nil || p.current == nil {
		return unsupportedCurrent("cull occurrence binding requires its raw draw view")
	}
	c := p.current
	c.cullBound = CurrentCullProjection{}
	if c.cull.IsZero() || !c.rawShaderDraw || index < 0 || index >= len(p.Shapes) {
		return unsupportedCurrent("cull occurrence binding is outside its executed Shapes")
	}
	item, err := c.cull.Row(index)
	if err != nil {
		return err
	}
	if uint32(item.Object) != p.Shapes[index].Object {
		return unsupportedCurrent("cull Shapes changed their original output order")
	}
	if err := item.cull.validateItem(c.tree, item); err != nil {
		return err
	}
	c.cullBound = item.cull
	return nil
}

func (p *Pose) ObserveShaderDraw() error {
	if p == nil || p.current == nil || !p.current.rawShaderDraw {
		return errors.New("shader draw observation requires its raw CURRENT view")
	}
	return p.current.project(p)
}

func (s *CurrentTree) InstanceForShaderDrawObject(view CurrentView, object int) (*Pose, error) {
	view, err := s.shaderDrawObjectView(view, object)
	if err != nil {
		return nil, err
	}
	return s.instanceObject(view, nil, true, object)
}

func (s *CurrentTree) shaderDrawObjectView(view CurrentView, object int, projections ...CurrentCullProjection) (CurrentView, error) {
	if len(projections) > 1 {
		return CurrentView{}, unsupportedCurrent("single shader draw accepts only one cull span")
	}
	if len(projections) != 0 && !projections[0].IsZero() {
		projection := projections[0]
		if err := projection.validateView(s, view); err != nil {
			return CurrentView{}, err
		}
		item, err := projection.Row(0)
		if err != nil || projection.Len() != 1 || item.Object != object || !s.valid(object) || s.nodes[object].shape == nil {
			return CurrentView{}, unsupportedCurrent("single executed shader draw lost its exact Geometry ordinal")
		}
		return view, nil
	}
	root, err := s.currentDrawRoot(view.Root)
	if err != nil {
		return CurrentView{}, err
	}
	view.Root = root
	if !s.valid(object) || s.nodes[object].shape == nil || view.Import < 0 || view.Import >= len(s.imports) || s.nodes[object].currentDrawImport() != s.imports[view.Import] || !s.VisibleFrom(view.Root, object) {
		return CurrentView{}, errors.New("single shader draw requires its reached visible Geometry/import")
	}
	return view, nil
}

func (s *CurrentTree) instance(view CurrentView, profile *SkinCPUProjection, rawShaderDraw bool) (*Pose, error) {
	return s.instanceObject(view, profile, rawShaderDraw, -1)
}

func (s *CurrentTree) instanceObject(view CurrentView, profile *SkinCPUProjection, rawShaderDraw bool, drawObject int) (*Pose, error) {
	return s.instanceDraw(view, profile, rawShaderDraw, drawObject, nil)
}

func (s *CurrentTree) instanceDraw(view CurrentView, profile *SkinCPUProjection, rawShaderDraw bool, drawObject int, scratch *CurrentShaderDrawScratch, projections ...CurrentCullProjection) (*Pose, error) {
	if len(projections) > 1 {
		return nil, unsupportedCurrent("shader draw accepts only one cull span")
	}
	var projection CurrentCullProjection
	if len(projections) != 0 {
		projection = projections[0]
	}
	root, err := view.Root, error(nil)
	if projection.IsZero() {
		root, err = s.currentDrawRoot(view.Root)
	} else {
		err = projection.validateView(s, view)
	}
	if err != nil || view.Import < 0 || view.Import >= len(s.imports) || view.Space >= 0 && !s.valid(view.Space) {
		return nil, errors.New("invalid CURRENT view")
	}
	origin := s.imports[view.Import]
	rig := *origin.rig
	geometry := *rig.geometry
	if scratch == nil {
		geometry.Walk.Records = make([]NIFRecordRange, len(s.nodes))
		rig.graph = make([]sceneObject, len(s.nodes))
		rig.order = nil
	} else {

		scratch.prepare(len(s.nodes))
		geometry.Walk.Records, rig.graph, rig.order = scratch.records, scratch.graph, scratch.order
		defer func() {
			scratch.order = rig.order
			scratch.shapes = rig.shapes
		}()
	}
	rig.geometry = &geometry
	rig.shapes, rig.skins = nil, nil
	if scratch != nil {
		rig.shapes = scratch.shapes[:0]
	}
	rig.billboards = false
	var visit func(int)
	visit = func(id int) {
		n := s.nodes[id]
		if n == nil {
			return
		}
		record := *n.record
		if scratch == nil {
			local := rawPlotTransform(n.local)
			record.Local = &local
		} else {
			scratch.locals[id] = rawPlotTransform(n.local)
			record.Local = &scratch.locals[id]
		}
		record.Index = uint32(id)
		record.BillboardMode = n.projectedBillboardMode()
		geometry.Walk.Records[id] = record
		rig.graph[id] = sceneObject{parent: n.parent, order: len(rig.order)}
		rig.order = append(rig.order, id)
		rig.billboards = rig.billboards || record.BillboardMode != nil
		for _, child := range n.children {
			if child >= 0 {
				visit(child)
			}
		}
	}

	for id, n := range s.nodes {
		if n != nil && n.parent < 0 {
			visit(id)
		}
	}
	var shapes func(int) error
	shapes = func(id int) error {
		n := s.nodes[id]
		if n.currentDrawImport() == origin && n.shape != nil && (drawObject < 0 || id == drawObject) {
			shape := n.currentShape()
			shape.Object = uint32(id)
			rig.shapes = append(rig.shapes, shape)
			rig.skins = append(rig.skins, nil)
		}
		for _, child := range n.children {
			if child >= 0 {
				if err := shapes(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if projection.IsZero() && scratch != nil && drawObject >= 0 {

		index := rig.graph[drawObject].order
		if index < 0 || index >= len(rig.order) || rig.order[index] != drawObject {
			return nil, errors.New("single shader draw lost its physical Geometry")
		}
		shape := s.nodes[drawObject].currentShape()
		shape.Object = uint32(drawObject)
		rig.shapes = append(rig.shapes, shape)
		rig.skins = append(rig.skins, nil)
	} else if projection.IsZero() {
		if err := shapes(root); err != nil {
			return nil, err
		}
	} else {
		for index := 0; index < projection.Len(); index++ {
			item, err := projection.Row(index)
			if err != nil {
				return nil, err
			}
			n := s.nodes[item.Object]
			if n.shape == nil || n.currentDrawImport() != origin || drawObject >= 0 && item.Object != drawObject {
				return nil, missingGeometryPose(n, projection.first+index)
			}
			shape := n.currentShape()
			shape.Object = uint32(item.Object)
			rig.shapes = append(rig.shapes, shape)
			rig.skins = append(rig.skins, nil)
		}
	}
	var pose *Pose
	var correction []affine
	var corrected []bool
	if scratch == nil {
		pose = rig.instance(!rawShaderDraw)
		correction, corrected = make([]affine, len(s.nodes)), make([]bool, len(s.nodes))
	} else {
		pose = rig.instanceWithStorage(!rawShaderDraw, scratch.world, scratch.hidden, scratch.poseShapes)

		scratch.poseShapes = pose.Shapes
		correction, corrected = scratch.correction, scratch.corrected
	}
	origin.controls.bindCurrentProperties(pose)
	pose.current = &currentPose{rawShaderDraw: rawShaderDraw, drawObject: drawObject, singleObject: drawObject >= 0, skinCPU: profile, tree: s, space: view.Space, root: root, importIndex: view.Import, correction: correction, corrected: corrected, objects: len(s.nodes), skins: make([]currentSkinPose, len(pose.Shapes))}
	pose.current.cull = projection
	if scratch != nil && drawObject >= 0 && projection.IsZero() {
		scratch.drawPath = rawDrawResize(scratch.drawPath, len(s.nodes))
		pose.current.drawPath = scratch.drawPath
	}
	if err := pose.current.projectSkins(pose); err != nil {
		return nil, err
	}
	if err := pose.current.projectUnitProperties(pose); err != nil {
		return nil, err
	}
	return pose, nil
}

func (c *currentPose) project(p *Pose) error {
	tree := c.tree
	if len(tree.nodes) != c.objects {
		return errors.New("CURRENT topology changed after creating its draw view")
	}
	if !c.cull.IsZero() {
		if err := c.cull.validateView(tree, CurrentView{Import: c.importIndex, Root: c.root, Space: c.space}); err != nil {
			return err
		}
		if err := c.cull.checkEyeBasis(p.Viewpoint, p.CameraBasis); err != nil {
			return err
		}
	}
	if err := c.projectSkins(p); err != nil {
		return err
	}
	inverse := matrixRawIdentity()
	if c.space >= 0 {
		raw := rawPlotTransform(tree.nodes[c.space].world)
		var err error
		inverse, err = matrix(&raw).inverse()
		if err != nil {
			return err
		}
	}
	clear(c.corrected)
	if !c.cull.IsZero() {
		for _, id := range p.rig.order {
			raw := rawPlotTransform(tree.nodes[id].world)
			p.world[id], p.hidden[id] = matrix(&raw), true
			if p.scales != nil {
				p.scales[id] = p.rootScale * tree.nodes[id].world.Scale
			}
		}
		for index := 0; index < c.cull.Len(); index++ {
			item, err := c.cull.Row(index)
			if err != nil {
				return err
			}
			p.hidden[item.Object] = false
		}
	} else {

		if c.drawPath != nil {
			clear(c.drawPath)
			if tree.VisibleFrom(c.root, c.drawObject) {
				for id := c.drawObject; ; id = tree.nodes[id].parent {
					c.drawPath[id] = true
					if id == c.root {
						break
					}
				}
			}
		}
		for _, id := range p.rig.order {
			node := tree.nodes[id]
			raw := rawPlotTransform(node.world)
			base := inverse.compose(matrix(&raw))
			world := base
			if node.parent >= 0 && c.corrected[node.parent] {
				world = c.correction[node.parent].compose(base)
				c.correction[id], c.corrected[id] = c.correction[node.parent], true
			}
			var hidden bool
			if c.drawPath != nil {
				hidden = !c.drawPath[id]
			} else {
				hidden = !tree.VisibleFrom(c.root, id) || c.singleObject && !tree.VisibleFrom(id, c.drawObject)
			}
			record := &p.rig.geometry.Walk.Records[id]
			if !hidden && record.BillboardMode != nil {
				var err error
				world, err = p.faceBillboard(record, world)
				if err != nil {
					return err
				}
				back, err := base.inverse()
				if err != nil {
					return err
				}
				c.correction[id], c.corrected[id] = world.compose(back), true
			}
			p.world[id], p.hidden[id] = world, hidden
			if p.scales != nil {
				p.scales[id] = p.rootScale * float32(base.uniform)
			}
		}
	}
	for _, ref := range c.external {
		world, err := ref.world()
		if err != nil {
			return err
		}
		raw := rawPlotTransform(world)
		p.world[c.externalIndex[ref]] = inverse.compose(matrix(&raw))
	}
	return c.projectUnitProperties(p)
}

func matrixRawIdentity() affine {
	return affine{uniform: 1, basis: [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}}
}

func (p *Pose) currentOverrides(overrides map[int]PoseNode) error {
	if len(overrides) != 0 || p.PlotNodeTranslations != nil || p.placement != nil {
		return fmt.Errorf("CURRENT draw projection cannot own Local overrides")
	}
	return p.current.project(p)
}

func (p *Pose) CurrentDrawWorld(object uint32) (lsystem.DefinitionTransform, error) {
	c := p.current
	if c != nil && !c.cull.IsZero() {
		if err := c.cull.validateTree(c.tree); err != nil {
			return lsystem.DefinitionTransform{}, err
		}
	}
	if c == nil || !c.tree.valid(int(object)) {
		return lsystem.DefinitionTransform{}, errors.New("draw World requires a CURRENT object")
	}
	if !c.corrected[object] {
		return c.tree.nodes[object].world, nil
	}
	world := p.world[object]
	if c.space >= 0 {
		frame := rawPlotTransform(c.tree.nodes[c.space].world)
		world = matrix(&frame).compose(world)
	}
	if world.uniform == 0 {
		return lsystem.DefinitionTransform{}, errors.New("collapsed billboard draw World")
	}
	result := lsystem.DefinitionTransform{Scale: float32(world.uniform)}
	for i, v := range world.basis {
		result.Rotation[i] = float32(v / world.uniform)
	}
	for i, v := range world.t {
		result.Translation[i] = float32(v)
	}
	return result, nil
}

func (p *Pose) CurrentDrawTransform(object uint32) ([12]float64, error) {
	if c := p.current; c != nil && !c.cull.IsZero() {
		if err := c.cull.validateTree(c.tree); err != nil {
			return [12]float64{}, err
		}
	}
	if p.current == nil || !p.current.tree.valid(int(object)) || int(object) >= len(p.world) {
		return [12]float64{}, errors.New("draw transform requires a CURRENT object")
	}
	w := p.world[object]
	var out [12]float64
	copy(out[:9], w.basis[:])
	copy(out[9:], w.t[:])
	return out, nil
}

func unboundGeometryData(r *NIFRecordRange) bool {
	if r == nil || (r.Type != "NiTriShape" && r.Type != "NiTriStrips") {
		return false
	}
	for _, ref := range r.References {
		if ref.Role == "geometry-data" {
			return ref.Value == -1
		}
	}
	return false
}

func missingGeometryPose(n *plotCurrentAV, ordinal int) error {
	if n.shape == nil && n.geometry != nil && n.geometry.data == nil && unboundGeometryData(n.record) {
		return unsupportedCurrent("DRAW ordinal %d reached #%d %s %q with a NULL geometry-data link", ordinal, n.record.Index, n.record.Type, n.record.Name)
	}
	return unsupportedCurrent("executed draw output has no qualified Geometry pose receiver at ordinal%d", ordinal)
}

func (s *CurrentTree) CullShapeMetadata(view CurrentView, span CurrentCullProjection, eye NIFVec3, basis NIFMatrix3Raw) (RestShape, error) {
	if span.Len() != 1 {
		return RestShape{}, unsupportedCurrent("structural read requires exactly one executed Geometry")
	}
	if err := span.validateView(s, view); err != nil {
		return RestShape{}, err
	}
	if view.Import < 0 || view.Import >= len(s.imports) {
		return RestShape{}, errors.New("invalid CURRENT view")
	}
	item, err := span.Row(0)
	if err != nil {
		return RestShape{}, err
	}
	origin := s.imports[view.Import]
	n := s.nodes[item.Object]
	if n.shape == nil || n.currentDrawImport() != origin {
		return RestShape{}, missingGeometryPose(n, span.first)
	}

	rows := [1]RestShape{n.currentShape()}
	pose := Pose{Shapes: rows[:]}
	pose.Shapes[0].Object = uint32(item.Object)
	origin.controls.bindCurrentProperties(&pose)
	var storage [1][]string
	files := storage[:]
	if err := projectCurrentDrawProperties(s, pose.Shapes, &files); err != nil {
		return RestShape{}, err
	}
	if err := span.checkEyeBasis(&eye, &basis); err != nil {
		return RestShape{}, err
	}
	return pose.Shapes[0], nil
}
