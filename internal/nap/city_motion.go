// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"

	"bonasusx5/internal/lsystem"
)

type cityChannels struct {
	source *InlineRig
	skin   *SkinCPUProjection
}

type cityShapeMotion struct {
	local bool
	index int
}

func (r *Rig) bindCityMotion(parts []CityPart, indices map[int]int, profile *SkinCPUProjection) {
	found := r.billboards
	for i := range r.geometry.Walk.Records {
		t := r.geometry.Walk.Records[i].Type
		if t == "NiTransformController" || t == "NiKeyframeController" {
			found = true
			break
		}
	}
	if !found {
		return
	}
	src, err := r.modelChannels()
	if err != nil {
		parts[len(parts)-1].MotionIssue = err.Error()
		return
	}
	active := make(map[int]bool)
	src.channels = slices.DeleteFunc(src.channels, func(ch inlineChannel) bool {
		if ch.clock.Flags&0x28 != 8 || ch.transform == nil && ch.transformInput == nil && ch.path == nil {
			return true
		}
		active[ch.node] = true
		return false
	})
	if len(active) == 0 && !r.billboards {
		return
	}
	channels := &cityChannels{source: src, skin: profile}
	for i := range parts {
		part := &parts[i]
		affected := func(id int) bool {
			for ; id >= 0 && id != part.Root; id = r.graph[id].parent {
				if active[id] || r.geometry.Walk.Records[id].BillboardMode != nil {
					return true
				}
			}
			return false
		}
		for j := range part.Shapes {
			g := &part.Shapes[j]
			object := int(g.Shape.Object)
			index := indices[object]
			skin := r.skins[index]
			local := affected(object)
			if !local && (skin == nil || !slices.ContainsFunc(skin.instance.Bones, func(id int32) bool { return affected(int(id)) })) {
				continue
			}
			g.motion = &cityShapeMotion{index: index, local: local}
			part.motion = channels
		}
	}
}

type CityMotion struct {
	play    *InlinePlayback
	src     *CityPart
	inverse affine
	eye     NIFVec3
	basis   NIFMatrix3Raw
}

func (part *CityPart) NewMotion(bank CurrentPathBankProcess) *CityMotion {
	if part.motion == nil {
		return nil
	}
	play := part.motion.source.Instance()
	play.pathBank = bank
	return &CityMotion{play: play, src: part}
}

func (g CityShape) Moving() bool { return g.motion != nil }

func (m *CityMotion) RequiresCamera() bool { return m.play.Pose.RequiresCamera() }

func (m *CityMotion) SetCamera(placed lsystem.DefinitionTransform, eye, forward, up, right [3]float32) error {
	const precision = lsystem.DefinitionPrecision24
	inverse, err := lsystem.InverseInstanceTransform(placed, precision)
	if err != nil {
		return err
	}
	pose := m.play.Pose
	source, err := pose.rig.graph[m.src.Root].world.definitionTransform()
	if err != nil {
		return err
	}
	camera, err := lsystem.ComposeInstanceTransform(source, inverse, precision)
	if err != nil {
		return err
	}
	local := lsystem.InstancePoint(camera, eye, precision)
	m.eye = NIFVec3{local[0], local[1], local[2]}
	for col, axis := range [3][3]float32{forward, up, right} {
		v := lsystem.RotateInstanceVector(camera.Rotation, axis, precision)
		m.basis[col], m.basis[3+col], m.basis[6+col] = v[0], v[1], v[2]
	}
	pose.Viewpoint, pose.CameraBasis = &m.eye, &m.basis
	return nil
}

func (m *CityMotion) Sample(at float32, cache *InlineTimeCache) error {
	if err := m.play.Sample(at, cache); err != nil {
		return err
	}
	if err := m.play.Pose.applyGraph(m.play.nodes); err != nil {
		return err
	}
	var err error
	m.inverse, err = m.play.Pose.world[m.src.Root].inverse()
	return err
}

func (m *CityMotion) Geometry(index int) (CityShape, error) {
	if index < 0 || index >= len(m.src.Shapes) {
		return CityShape{}, errors.New("city motion lost its shape")
	}
	g := m.src.Shapes[index]
	b := g.motion
	if b == nil {
		return g, nil
	}
	pose := m.play.Pose
	if b.local {
		local, err := m.inverse.compose(pose.world[g.Shape.Object]).definitionTransform()
		if err != nil {
			return CityShape{}, err
		}
		g.Local = local
	}
	if pose.rig.skins[b.index] != nil {
		shape, err := pose.citySkin(b.index, m.src.motion.skin)
		if err != nil {
			return CityShape{}, err
		}
		g.Shape = shape
	}
	return g, nil
}
