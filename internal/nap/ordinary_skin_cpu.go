// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/lsystem"
)

func (p *Pose) HasSoftwareSkin() bool {
	for _, skin := range p.rig.skins {
		if skin != nil && skin.indexed == nil {
			return true
		}
	}
	return false
}

func (p *Pose) EnableSoftwareSkin(profile *SkinCPUProjection, outerScale float32) error {
	if p == nil || p.rig == nil || p.current != nil {
		return errors.New("ordinary software Skin requires its ordinary pose owner")
	}
	if profile == nil || !profile.ready || !finite32(outerScale) || outerScale == 0 {
		return errors.New("ordinary software Skin requires a valid renderer projection and outer scale")
	}
	p.EnableRigidNormals(outerScale)
	p.ordinarySkinCPU = profile
	return nil
}

func (p *Pose) SuppliesSoftwareSkin(sh *RestShape) bool {
	if p == nil || !p.ordinarySkinReady || p.current != nil || p.rig == nil || p.ordinarySkinCPU == nil || !p.ordinarySkinCPU.ready ||
		sh == nil || sh.Coordinates != ShapeWorldSpace || sh.Bones <= 0 || sh.SkinIssue != "" ||
		len(sh.Positions) == 0 || len(sh.Positions) != len(sh.Data.Vertices) ||
		!sh.Data.HasNormals || len(sh.Normals) != len(sh.Positions) {
		return false
	}
	for i, skin := range p.rig.skins {
		if i < len(p.Shapes) && &p.Shapes[i] == sh {
			return skin != nil && skin.indexed == nil && len(skin.instance.Bones) == sh.Bones
		}
	}
	return false
}

type ordinarySkinCPUOperands struct {
	pose *Pose
	skin *poseSkin
}

func (o ordinarySkinCPUOperands) skinCPUData() *NIFSkinDataRaw {
	return &o.skin.data
}
func (o ordinarySkinCPUOperands) skinCPUBoneCount() int {
	return len(o.skin.instance.Bones)
}
func (o ordinarySkinCPUOperands) skinCPUDataCount() int {
	return len(o.skin.data.Bones)
}
func (o ordinarySkinCPUOperands) skinCPURootWorld() (lsystem.DefinitionTransform, error) {
	return o.world(o.skin.instance.SkeletonRoot)
}
func (o ordinarySkinCPUOperands) skinCPUBoneWorld(index int) (lsystem.DefinitionTransform, error) {
	if index < 0 || index >= len(o.skin.instance.Bones) {
		return lsystem.DefinitionTransform{}, errors.New("ordinary software Skin lost its bone link")
	}
	return o.world(o.skin.instance.Bones[index])
}
func (o ordinarySkinCPUOperands) world(object int32) (lsystem.DefinitionTransform, error) {
	if o.pose == nil || object < 0 || int(object) >= len(o.pose.world) {
		return lsystem.DefinitionTransform{}, errors.New("ordinary software Skin lost its sampled World")
	}
	return o.pose.world[object].definitionTransform()
}

func (world affine) definitionTransform() (lsystem.DefinitionTransform, error) {

	if world.uniform == 0 || math.IsNaN(world.uniform) || math.IsInf(world.uniform, 0) {
		return lsystem.DefinitionTransform{}, errors.New("ordinary pose has a collapsed or nonfinite World")
	}
	result := lsystem.DefinitionTransform{Scale: float32(world.uniform)}
	for i, value := range world.basis {
		result.Rotation[i] = float32(value / world.uniform)
	}
	for i, value := range world.t {
		result.Translation[i] = float32(value)
	}
	if result.Scale == 0 {
		return lsystem.DefinitionTransform{}, errors.New("ordinary pose World scale collapsed at its binary32 read")
	}
	if err := lsystem.ValidateInstanceTransform(result); err != nil {
		return lsystem.DefinitionTransform{}, fmt.Errorf("ordinary pose World: %w", err)
	}
	return result, nil
}

func (p *Pose) deformOrdinarySkin(profile *SkinCPUProjection, skin *poseSkin, shape *RestShape) error {
	if p.current != nil || skin == nil || skin.indexed != nil {
		return errors.New("ordinary software Skin received a different deformation owner")
	}
	n := len(shape.Data.Vertices)
	if len(shape.Positions) != n {
		shape.Positions = make([]NIFVec3, n)
	}
	if shape.Data.HasNormals {
		if len(shape.Normals) != n {
			shape.Normals = make([]NIFVec3, n)
		}
	} else {
		shape.Normals = nil
	}

	return profile.deformOperands(ordinarySkinCPUOperands{p, skin}, shape.Data, shape.Positions, shape.Normals)
}

func (p *Pose) materializeOrdinarySkinCPU(skin *poseSkin, shape *RestShape, world affine) error {
	if err := p.deformOrdinarySkin(p.ordinarySkinCPU, skin, shape); err != nil {
		return err
	}

	for i, position := range shape.Positions {
		value, err := vertex(world.apply(point(position)))
		if err != nil {
			return err
		}
		shape.Positions[i] = value
	}
	if len(shape.Normals) != 0 {
		if err := p.writeWorldNormals(shape.Object, world, shape.Normals, shape.Normals); err != nil {
			return err
		}
	}
	shape.Coordinates = ShapeWorldSpace
	return nil
}

func (p *Pose) writeWorldNormals(object uint32, world affine, source, target []NIFVec3) error {
	if len(source) != len(target) || int(object) >= len(p.scales) {
		return errors.New("fixed-function normal publication lost its stream or scale owner")
	}
	inverse, e := world.inverse()
	if e != nil {
		return e
	}
	scale := p.scales[object]
	normalize := scale < math.Float32frombits(0x3f7d70a4) || scale > math.Float32frombits(0x3f8147ae)
	for i, v := range source {
		var n [3]float64
		for row := range 3 {
			n[row] = (inverse.basis[row]*float64(v.X) + inverse.basis[row+3]*float64(v.Y) + inverse.basis[row+6]*float64(v.Z)) / float64(p.rootScale)
		}
		if normalize {
			length := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
			if length > 0 {
				for j := range n {
					n[j] /= length
				}
			}
		}
		target[i], e = vertex(n)
		if e != nil {
			return e
		}
	}
	return nil
}
