// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"slices"
)

type currentSkinPose struct {
	prepared bool
	handle   *CurrentSkinInstance
	state    *currentSkinState
}

func poseSkinView(state *currentSkinState, shape *RestShape, link func(currentSkinAVRef) (int32, error)) (*poseSkin, error) {
	return poseSkinViewForCPU(state, shape, link, false)
}

func poseSkinViewForCPU(state *currentSkinState, shape *RestShape, link func(currentSkinAVRef) (int32, error), software bool) (*poseSkin, error) {
	if state.data == nil || len(state.bones) != len(state.data.value.Bones) || !state.data.value.HasVertexWeights {
		return nil, errors.New("software skin requires matched bones and authored vertex weights")
	}
	value := &poseSkin{instance: state.source, data: state.data.value}
	var err error
	value.instance.SkeletonRoot, err = link(state.root)
	if err != nil {
		return nil, err
	}
	value.instance.Bones = make([]int32, len(state.bones))
	for index, ref := range state.bones {
		value.instance.Bones[index], err = link(ref)
		if err != nil {
			return nil, err
		}
	}
	shape.SkinIssue = ""
	shape.Bones = len(state.bones)
	value.instance.Partition = -1
	if state.partition != nil {
		value.instance.Partition = int32(state.partition.value.RecordIndex)
	}
	if software {

		return value, nil
	}
	switch shape.Shader {
	case "TCiv4SkinningNoTColorFOW", "TCiv4Skinning", "TCiv4SkinningNoTeamColor":
		if state.partition == nil {
			err = errors.New("named skin lacks indexed normals or partition")
		} else {
			value.indexed, err = plotPartitionVertices(state.partition.value, len(state.bones), shape)
			if value.indexed != nil {

				value.indexed.source = &state.partition.value
			}
		}
		if err != nil {
			if shape.Shader == "TCiv4SkinningNoTColorFOW" {
				return nil, err
			}

			shape.SkinIssue = err.Error()
		}
	}
	if value.indexed == nil {

		value.data.Bones = slices.Clone(state.data.value.Bones)
	}
	return value, nil
}

func observeCurrentSkinWeights(state *currentSkinState, dst *poseSkin, vertices int) error {
	for index, bone := range state.data.value.Bones {
		weights, err := currentSkinBoneWeights(bone)
		if err != nil {
			return fmt.Errorf("CURRENT Skin bone %d: %w", index, err)
		}

		unchanged := dst != nil && dst.weightsValidated && dst.data.Bones[index].DeclaredWeightCount == bone.DeclaredWeightCount && len(dst.data.Bones[index].Weights) == len(weights)
		if unchanged && len(weights) != 0 {
			unchanged = &dst.data.Bones[index].Weights[0] == &weights[0]
		}
		if !unchanged {
			for _, weight := range weights {
				if int(weight.Vertex) >= vertices {
					return errors.New("current Skin references missing geometry vertex")
				}
			}
		}
		if dst != nil {
			dst.data.Bones[index] = bone
			dst.data.Bones[index].Weights = weights
		}
	}
	if dst != nil {
		dst.weightsValidated = true
	}
	return nil
}

func (c *currentPose) skinLink(p *Pose, ref currentSkinAVRef) (int32, error) {
	id, err := ref.object()
	if err != nil {
		return -1, err
	}
	if ref.origin.tree == c.tree {
		return int32(id), nil
	}

	if c.externalIndex == nil {
		c.externalIndex = make(map[currentSkinAVRef]int)
	}
	if index, exists := c.externalIndex[ref]; exists {
		return int32(index), nil
	}
	index := len(p.world)
	c.externalIndex[ref] = index
	c.external = append(c.external, ref)
	p.world = append(p.world, affine{})
	p.hidden = append(p.hidden, false)
	if p.scales != nil {
		p.scales = append(p.scales, 0)
	}
	return int32(index), nil
}

func (c *currentPose) projectSkins(p *Pose) error {
	if c.rawShaderDraw {
		return nil
	}
	changed := false
	for index := range p.Shapes {
		node := c.tree.nodes[p.Shapes[index].Object]
		view := &c.skins[index]
		var state *currentSkinState
		var err error
		if node.skin != nil {
			state, err = c.tree.currentSkin(node.skin)
			if err != nil {
				return err
			}
		}

		if !view.prepared || view.handle != node.skin || view.state != state {
			changed = true
			break
		}
	}
	if !changed {
		return nil
	}

	clear(c.external)
	c.external = c.external[:0]
	clear(c.externalIndex)
	p.world, p.hidden = p.world[:c.objects], p.hidden[:c.objects]
	if p.scales != nil {
		p.scales = p.scales[:c.objects]
	}
	clear(c.skins)
	clear(p.rig.skins)
	for index := range p.Shapes {
		shape := &p.Shapes[index]
		shape.Data = p.sourceShapeData(index)
		node := c.tree.nodes[shape.Object]
		view := &c.skins[index]
		var state *currentSkinState
		var err error
		if node.skin != nil {
			state, err = c.tree.currentSkin(node.skin)
			if err != nil {
				return err
			}
		}
		var skin *poseSkin
		if state != nil {
			skin, err = poseSkinViewForCPU(state, shape, func(ref currentSkinAVRef) (int32, error) {
				return c.skinLink(p, ref)
			}, c.skinCPU != nil)
			if err != nil {
				return fmt.Errorf("CURRENT Geometry %d Skin projection: %w", shape.Object, err)
			}
		} else {
			shape.Bones, shape.SkinIssue = 0, ""
		}
		p.rig.skins[index] = skin
		shape.Normals = nil
		if skin != nil && skin.indexed != nil {
			shape.Normals = make([]NIFVec3, len(shape.Data.Vertices))
			if len(p.palette) < len(skin.data.Bones) {
				p.palette = make([]affine, len(skin.data.Bones))
			}
		} else if skin == nil && p.scales != nil && len(shape.Data.Normals) == len(shape.Data.Vertices) {
			shape.Normals = make([]NIFVec3, len(shape.Data.Vertices))
		}
		*view = currentSkinPose{prepared: true, handle: node.skin, state: state}
	}
	return nil
}

func (i *CurrentImport) describeCurrentSkin(node *plotCurrentAV, shape *RestShape) (*poseSkin, error) {
	if node.skin == nil {
		shape.Bones, shape.SkinIssue = 0, ""
		return nil, nil
	}
	state, err := i.tree.currentSkin(node.skin)
	if err != nil {
		return nil, err
	}
	value, err := poseSkinView(state, shape, func(ref currentSkinAVRef) (int32, error) {
		id, err := ref.object()
		if err != nil {
			return -1, err
		}
		if ref.origin != i {
			return -1, unsupportedCurrent("Plot description requires its actual Skin target namespace")
		}
		return int32(i.tree.nodes[id].source), nil
	})
	if err != nil {
		return nil, err
	}

	if value.indexed == nil {
		if err := observeCurrentSkinWeights(state, value, len(shape.Data.Vertices)); err != nil {
			return nil, err
		}
	}
	return value, nil
}
