// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/pc24"
)

func (d *CurrentGeometryData) updateLegacyParticleMeshChildren() error {
	if err := d.live(); err != nil {
		return err
	}
	if d.current.kind != "NiParticleMeshesData" || d.legacyParticles == nil || d.legacyParticles.meshes == nil {
		return unsupportedCurrent("legacy MeshData World requires its constructed derived allocation")
	}
	p := d.legacyParticles
	for index := 0; index < int(p.active); index++ {

		member := &p.meshes.node
		if member.pendingRetain {
			return unsupportedCurrent("legacy MeshData World reached an unfinished +5C store")
		}
		node := member.value.av
		if node == nil {
			return unsupportedCurrent("legacy MeshData World reached NULL or non-AV +5C")
		}
		tree, _, err := (CurrentAVReference{node: node}).Resolve()
		if err != nil {
			return err
		}
		count, err := currentAVChildSlotCount(node)
		if err != nil {
			return err
		}
		if index >= count {
			continue
		}
		childID := node.children[index]
		if childID < 0 {
			continue
		}
		if !tree.valid(childID) {
			return unsupportedCurrent("legacy MeshData World reached an unavailable child")
		}
		child := tree.nodes[childID]
		life, err := currentAVLifetimeOf(child)
		if err != nil {
			return err
		}
		if life.terminal {
			return unsupportedCurrent("legacy MeshData World reached a terminal child")
		}
		if d.value == nil || index >= len(d.value.Vertices) {
			return unsupportedCurrent("legacy mesh transform: position is missing")
		}
		position := d.value.Vertices[index]
		child.local.Translation = [3]float32{position.X, position.Y, position.Z}
		if p.arrays.Rotations != nil {
			if index >= len(p.arrays.Rotations) || (index+1)*4 > p.rotationWords {
				return unsupportedCurrent("legacy mesh transform: rotation is unknown")
			}
			child.local.Rotation = [9]float32(matrix24(p.arrays.Rotations[index]))
		}
		if index >= len(p.arrays.Sizes) || (index+1)*4 > p.sizesReadBytes {
			return unsupportedCurrent("legacy mesh transform: size is unknown")
		}
		if !p.radiiKnown || index >= len(p.arrays.Radii) {
			return unsupportedCurrent("legacy mesh transform: radius is unknown")
		}
		child.local.Scale = float32(math.Abs(pc24.Mul(float64(p.arrays.Sizes[index]), float64(p.arrays.Radii[index]))))
	}
	return nil
}

func (s *CurrentTree) updateLegacyParticleMeshWorld(id int, op CurrentUpdate) error {
	node := s.nodes[id]
	if node.geometry == nil {
		return unsupportedCurrent("legacy Mesh World lacks its physical B4 storage")
	}
	data := node.geometry.data
	if err := data.live(); err != nil {
		return err
	}
	if data.current.kind != "NiParticleMeshesData" || data.legacyParticles == nil || data.legacyParticles.meshes == nil {
		return unsupportedCurrent("legacy Mesh World lacks its derived Data allocation")
	}
	member := &data.legacyParticles.meshes.node
	if member.pendingRetain {
		return unsupportedCurrent("legacy Mesh World reached an unfinished +5C store")
	}
	captured := member.value.av
	if err := data.updateLegacyParticleMeshChildren(); err != nil {
		return err
	}

	target, targetID, err := (CurrentAVReference{node: captured}).Resolve()
	if err != nil {
		return err
	}
	if captured.effectLifetime.terminal {
		return unsupportedCurrent("legacy Mesh World reached a terminal +5C AV")
	}
	captured.local.Rotation, captured.local.Translation = node.world.Rotation, node.world.Translation
	captured.local.Scale = float32(math.Abs(float64(node.world.Scale)))
	if !node.legacyMeshTimeKnown {
		return unsupportedCurrent("legacy Mesh World reached unknown constructor C0 time")
	}
	call := CurrentUpdate{
		Time: math.Float32frombits(node.legacyMeshTime), VisitHidden: true,
		Controllers: false, legacyMeshActive: op.legacyMeshActive,
	}
	if err := target.updateAV(targetID, call, false); err != nil {
		return err
	}
	if err := data.live(); err != nil {
		return err
	}
	meshes := data.legacyParticles.meshes
	if !meshes.dirtyKnown {
		return unsupportedCurrent("legacy Mesh World reached unknown captured Data dirty byte")
	}
	if meshes.dirty {
		if err := s.prepareCurrentProperties(id); err != nil {
			return err
		}
		if err := s.RefreshLightScopes(id); err != nil {
			return err
		}
		if err := data.live(); err != nil {
			return err
		}
		meshes.dirty = false
	}
	return nil
}
