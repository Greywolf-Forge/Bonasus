// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/lsystem"
)

func (s *currentSkinState) dataBoneLinks() ([]currentSkinAVRef, bool) {
	if s == nil || s.data == nil {
		return nil, false
	}
	n := len(s.data.value.Bones)
	if (s.data.boneCountKnown && uint64(s.data.boneCount) != uint64(n)) || n > len(s.bones) {
		return nil, false
	}
	return s.bones[:n:n], true
}

func (n *plotCurrentAV) skinBound(tree *CurrentTree) (lsystem.SceneBound, error) {
	const pc = lsystem.DefinitionPrecision24
	if n.skin == nil || tree == nil {
		return lsystem.SceneBound{}, errors.New("CURRENT skin lacks matched bone spheres")
	}
	skin, err := tree.currentSkin(n.skin)
	if err != nil {
		return lsystem.SceneBound{}, err
	}
	if n.geometry != nil && !n.effectSnapshot && n.geometry.skin != skin {
		return lsystem.SceneBound{}, unsupportedCurrent("Skin bound lost its actual Geometry+B8 bank identity")
	}
	bones, ok := skin.dataBoneLinks()
	if !ok || len(bones) == 0 {
		return lsystem.SceneBound{}, errors.New("CURRENT skin lacks matched bone spheres")
	}
	var merged lsystem.SceneBound
	for slot, ref := range bones {
		world, err := ref.world()
		if err != nil {
			return merged, err
		}
		sphere := skin.data.value.Bones[slot].Bounds
		bound, err := lsystem.TransformSceneBound(lsystem.SceneBound{Center: [3]float32{sphere.Center.X, sphere.Center.Y, sphere.Center.Z}, Radius: sphere.Radius}, world, pc)
		if err != nil {
			return merged, err
		}
		if slot == 0 {
			merged = bound
		} else {
			merged, err = lsystem.MergeSceneBounds(merged, bound, pc)
			if err != nil {
				return merged, err
			}
		}
	}
	root, err := skin.root.world()
	if err != nil {
		return merged, err
	}
	inverse, err := lsystem.InverseInstanceTransform(root, pc)
	if err != nil {
		return merged, err
	}
	relative, err := lsystem.ComposeInstanceTransform(cityTRS(&skin.data.value.Transform), inverse, pc)
	if err != nil {
		return merged, err
	}
	model, err := lsystem.TransformSceneBound(merged, relative, pc)
	if err != nil {
		return model, err
	}
	return lsystem.TransformSceneBound(model, n.world, pc)
}
