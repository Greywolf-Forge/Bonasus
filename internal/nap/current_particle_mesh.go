// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/lsystem"
	"math"
)

func (i *CurrentImport) sampleCurrentMeshOwner(owner, object int, at float32) (int32, error) {
	if i.actor != nil {
		return -1, unsupportedCurrent("managed MeshSystem copy/update requires its actor caller")
	}
	records := i.rig.geometry.Walk.Records
	ids, err := currentControllerChain(records, owner)
	if err != nil {
		return -1, err
	}
	deferred := int32(-1)
	for _, id := range ids {
		if records[id].Type == "NiPSysUpdateCtlr" {
			deferred = id
			continue
		}
		if err := i.sampleCurrentControllers([]int32{id}, owner, object, at); err != nil {
			return deferred, err
		}
	}
	return deferred, nil
}

type CurrentMeshParticleRuntime interface {
	MeshParticleWorldBound(occurrence int) (lsystem.SceneBound, error)
	CompleteMeshParticleUpdate(occurrence int, at float32, controllers bool) error
}

func (s *CurrentTree) SetParticleMeshNodeWorld(object int, world lsystem.DefinitionTransform) error {
	if !s.valid(object) || s.nodes[object].replaced || s.nodes[object].record == nil || s.nodes[object].record.Type != "NiNode" {
		return unsupportedCurrent("MeshData World requires its current NiNode owner")
	}
	node := s.nodes[object]
	node.local = world
	node.local.Scale = math.Float32frombits(math.Float32bits(world.Scale) & 0x7fffffff)
	var parent *lsystem.DefinitionTransform
	if node.parent >= 0 {
		parent = &s.nodes[node.parent].world
	} else if s.ownerSet && object == s.root {
		parent = &s.owner
	}
	updateCurrentAVWorld(&node.world, parent, node.local)
	return s.updateCurrentAVCollision(object)
}
