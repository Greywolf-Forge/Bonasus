// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"strings"
)

type ModelTree struct{ Parts []*ModelPart }

type ModelPart struct {
	Pose              *Pose
	Path              string
	textures          map[uint32]string
	children          map[int][]*ModelPart
	overrides         map[int]PoseNode
	root              int
	parentNeedsCamera bool
	play              *InlinePlayback
	parent            *ModelPart
}

type modelObject struct {
	part  *ModelPart
	index int
}

func (r *Rig) modelScope() (*Rig, int, error) {
	root, err := CurrentSourceCallerFirstNode.selectRootRecord(r)
	if err != nil {
		return nil, 0, err
	}
	if r.geometry.Walk.Records[root].Local == nil {
		return nil, 0, errors.New("named model root lacks a transform")
	}
	for _, i := range r.order {
		if i != root && r.graph[i].parent < 0 {
			return r.attachedModel(root), root, nil
		}
	}
	return r, root, nil
}

func (r *Rig) attachedModel(root int) *Rig {
	records := r.geometry.Walk.Records
	attached := attachedAVs(records, int32(root))
	view := *r
	view.order, view.shapes, view.skins = nil, nil, nil
	view.billboards = false
	for _, i := range r.order {
		if attached[i] {
			view.order = append(view.order, i)
			view.billboards = view.billboards || records[i].BillboardMode != nil
		}
	}
	for i, sh := range r.shapes {
		if attached[sh.Object] {
			view.shapes = append(view.shapes, sh)
			view.skins = append(view.skins, r.skins[i])
		}
	}
	return &view
}

func newModelPart(rig *Rig, path string) (*ModelPart, error) {
	view, root, err := rig.modelScope()
	if err != nil {
		return nil, err
	}
	return &ModelPart{Pose: view.Instance(), Path: path, root: root}, nil
}

func NewModelTree(rig *Rig, path string) (*ModelTree, error) {
	p, e := newModelPart(rig, path)
	if e != nil {
		return nil, e
	}
	return &ModelTree{Parts: []*ModelPart{p}}, nil
}

func (m *ModelTree) PlaceAtOrigin() {
	p := m.Parts[0]
	p.Pose.placement = &modelPlacement{root: p.root, scale: 1, zeroOrigin: true}
}

func (p *ModelPart) ModelChannels() (*InlineRig, error) {
	return p.Pose.rig.modelChannels()
}

func (r *Rig) modelChannels() (*InlineRig, error) {
	walk := r.geometry.Walk
	if len(walk.Roots) == 0 {
		return nil, errors.New("model lacks a scene root")
	}
	walk.Roots = walk.Roots[:1:1]
	return prepareInlineChannels(r, walk, true)
}

func (p *ModelPart) BindMotion(src *InlineRig) (*InlinePlayback, error) {
	if p.play != nil {
		return nil, errors.New("model already has a controller owner")
	}
	if src == nil || src.rig == nil || src.rig.geometry != p.Pose.rig.geometry || src.stateOnly {
		return nil, errors.New("model channels do not belong to this pose")
	}
	if len(src.channels) == 0 {
		return nil, nil
	}
	play := src.bindInstance(nil, p.Pose)
	p.play = play
	if p.overrides != nil {
		play.nodes = p.overrides
	} else {
		p.overrides = play.nodes
	}
	return play, nil
}

func (p *Pose) mayShow(id int, overrides map[int]PoseNode, play *InlinePlayback) bool {
	for ; id >= 0; id = p.rig.graph[id].parent {
		hidden := p.avHidden(id, p.rig.geometry.Walk.Records[id].Flags)
		if n, ok := overrides[id]; ok {
			hidden = n.Hidden
		}
		if hidden && !play.canChangeVisibility(id) {
			return false
		}
	}
	return true
}

func (p *InlinePlayback) canChangeVisibility(id int) bool {
	if p != nil {
		for _, c := range p.source.channels {
			if c.node == id && c.visibility && c.boolInput != nil && c.clock.Flags&0x28 == 8 {
				return true
			}
		}
	}
	return false
}

func (p *InlinePlayback) MayShow(object uint32) bool {
	return p.Pose.mayShow(int(object), p.nodes, p)
}

func (p *ModelPart) MayShow(object uint32) bool {
	id := int(object)
	for {
		if !p.Pose.mayShow(id, p.overrides, p.play) {
			return false
		}
		if p.parent == nil {
			return true
		}
		id, p = p.Pose.placement.parentRoot, p.parent
	}
}

func (p *ModelPart) HasAnimatedParent() bool {
	for p = p.parent; p != nil; p = p.parent {
		if p.play != nil {
			return true
		}
	}
	return false
}

func (p *ModelPart) NeedsCameraUpdate() bool         { return p.Pose.RequiresCamera() || p.parentNeedsCamera }
func (p *ModelPart) Apply() error                    { return p.Pose.Apply(p.overrides) }
func (p *ModelPart) TextureFor(object uint32) string { return p.textures[object] }

func (o modelObject) find(match func(*NIFRecordRange) bool) (modelObject, bool) {
	stack := []modelObject{o}
	for len(stack) > 0 {
		last := len(stack) - 1
		current := stack[last]
		stack = stack[:last]
		r := &current.part.Pose.rig.geometry.Walk.Records[current.index]
		if match(r) {
			return current, true
		}
		added := current.part.children[current.index]
		for i := len(added) - 1; i >= 0; i-- {
			p := added[i]
			stack = append(stack, modelObject{p, p.root})
		}
		for i := len(r.References) - 1; i >= 0; i-- {
			ref := r.References[i]
			if strings.HasPrefix(ref.Role, "child[") && ref.Value >= 0 {
				stack = append(stack, modelObject{current.part, int(ref.Value)})
			}
		}
	}
	return modelObject{}, false
}
func (m *ModelTree) named(name string) (modelObject, bool) {
	if name == "" {
		return modelObject{}, false
	}
	r := m.Parts[0]
	return (modelObject{r, r.root}).find(func(v *NIFRecordRange) bool { return v.Name == name })
}

func (m *ModelTree) SetVisible(name string, visible bool) {
	o, ok := m.named(name)
	if !ok {
		return
	}
	p := o.part
	if p.overrides == nil {
		p.overrides = make(map[int]PoseNode)
	}
	local := p.Pose.rig.geometry.Walk.Records[o.index].Local
	n, ok := p.overrides[o.index]
	if !ok {
		n.Local = *local
	}
	n.Hidden = !visible
	p.overrides[o.index] = n
}

func (m *ModelTree) Attach(name, path string, load func(string) (*Rig, error)) error {
	o, ok := m.named(name)
	if !ok {
		return nil
	}
	record := &o.part.Pose.rig.geometry.Walk.Records[o.index]
	if !strings.HasSuffix(record.Type, "Node") {
		return nil
	}
	rig, err := load(path)
	if err != nil {
		return err
	}
	part, err := newModelPart(rig, path)
	if err != nil {
		return err
	}
	part.parent = o.part
	part.parentNeedsCamera = o.part.parentNeedsCamera
	for index := o.index; index >= 0 && !part.parentNeedsCamera; index = o.part.Pose.rig.graph[index].parent {
		part.parentNeedsCamera = o.part.Pose.rig.geometry.Walk.Records[index].BillboardMode != nil
	}
	scale := rig.geometry.Walk.Records[part.root].Local.Scale
	part.Pose.placement = &modelPlacement{root: part.root, parentRoot: o.index, parent: o.part.Pose, scale: scale}
	if o.part.children == nil {
		o.part.children = make(map[int][]*ModelPart)
	}
	o.part.children[o.index] = append(o.part.children[o.index], part)
	m.Parts = append(m.Parts, part)
	return nil
}

func (m *ModelTree) SetLastChildTexture(name, path string) error {
	o, ok := m.named(name)
	if !ok {
		return errors.New("feature texture target is absent: " + name)
	}
	if added := o.part.children[o.index]; len(added) > 0 {
		p := added[len(added)-1]
		o = modelObject{p, p.root}
	} else {
		child := -1
		for _, r := range o.part.Pose.rig.geometry.Walk.Records[o.index].References {
			if strings.HasPrefix(r.Role, "child[") {
				child = int(r.Value)
			}
		}
		if child < 0 {
			return nil
		}
		o.index = child
	}
	shape, ok := o.find(func(v *NIFRecordRange) bool { return v.Type == "NiTriShape" || v.Type == "NiTriStrips" })
	if !ok {
		return nil
	}
	if shape.part.textures == nil {
		shape.part.textures = make(map[uint32]string)
	}
	shape.part.textures[uint32(shape.index)] = path
	return nil
}
