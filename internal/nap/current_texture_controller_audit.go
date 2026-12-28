// SPDX-License-Identifier: MIT
package nap

import "slices"

type CurrentTextureControllerAudit struct {
	Import, Controller                                         int
	Present, Created                                           bool
	CandidateOwnerRecord                                       int
	Shader                                                     bool
	Slot                                                       uint16
	Operation                                                  uint32
	TargetPropertyOrdinal, TargetForeignOrdinal                int
	TargetAVImport, TargetAVOccurrence, TargetAVForeignOrdinal int
	CachePropertyOrdinal, CacheSlot                            int
	CacheShader                                                bool
	CacheForeignOrdinal                                        int
	Issue                                                      string
}
type currentTextureDescriptorReference struct {
	property, slot int
	shader         bool
}

func (s *CurrentTree) auditTextureControllers(properties map[*NIFTexturingPropertyRaw]int, bindings []CurrentTextureBindingAudit) []CurrentTextureControllerAudit {
	descriptors := make(map[*NIFTextureDescriptorRaw]currentTextureDescriptorReference)

	for _, binding := range bindings {
		if binding.PropertyOrdinal < 0 {
			continue
		}
		property := s.imports[binding.Import].controls.Pose.textures[binding.PropertyRecord]
		for slot := range property.Textures {
			p := &property.Textures[slot]
			if _, ok := descriptors[p]; !ok {
				descriptors[p] = currentTextureDescriptorReference{binding.PropertyOrdinal, slot, false}
			}
		}
		for slot := range property.ShaderTextures {
			p := &property.ShaderTextures[slot].Texture
			if _, ok := descriptors[p]; !ok {
				descriptors[p] = currentTextureDescriptorReference{binding.PropertyOrdinal, slot, true}
			}
		}
	}
	origins := make(map[*CurrentImport]int, len(s.imports))
	for ordinal, origin := range s.imports {
		if origin != nil {
			origins[origin] = ordinal
		}
	}
	foreignOrigins := make(map[*CurrentImport]int)
	foreignProperties := make(map[*NIFTexturingPropertyRaw]int)
	foreignDescriptors := make(map[*NIFTextureDescriptorRaw]int)
	var out []CurrentTextureControllerAudit
	observe := func(importID, id, owner int, created bool, value *currentTextureController) {
		row := CurrentTextureControllerAudit{Import: importID, Controller: id, Created: created, CandidateOwnerRecord: owner,
			TargetPropertyOrdinal: -1, TargetForeignOrdinal: -1, TargetAVImport: -1, TargetAVOccurrence: -1, TargetAVForeignOrdinal: -1, CachePropertyOrdinal: -1, CacheSlot: -1, CacheForeignOrdinal: -1}
		if value != nil {
			row.Present, row.Shader, row.Slot, row.Operation = true, value.shader, value.slot, value.operation
			if value.issue != nil {
				row.Issue = value.issue.Error()
			}
			if value.targetAV.origin != nil {
				row.TargetAVOccurrence = value.targetAV.occurrence
				if ordinal, ok := origins[value.targetAV.origin]; ok {
					row.TargetAVImport = ordinal
				} else {
					ordinal, ok := foreignOrigins[value.targetAV.origin]
					if !ok {
						ordinal = len(foreignOrigins)
						foreignOrigins[value.targetAV.origin] = ordinal
					}
					row.TargetAVForeignOrdinal = ordinal
				}
			}
			if value.target != nil {
				if ordinal, ok := properties[value.target]; ok {
					row.TargetPropertyOrdinal = ordinal
				} else {
					ordinal, ok := foreignProperties[value.target]
					if !ok {
						ordinal = len(foreignProperties)
						foreignProperties[value.target] = ordinal
					}
					row.TargetForeignOrdinal = ordinal
				}
			}
			if value.cached != nil {
				if ref, ok := descriptors[value.cached]; ok {
					row.CachePropertyOrdinal, row.CacheSlot, row.CacheShader = ref.property, ref.slot, ref.shader
				} else {
					ordinal, ok := foreignDescriptors[value.cached]
					if !ok {
						ordinal = len(foreignDescriptors)
						foreignDescriptors[value.cached] = ordinal
					}
					row.CacheForeignOrdinal = ordinal
				}
			}
		}
		out = append(out, row)
	}
	for importID, origin := range s.imports {
		if origin == nil {
			continue
		}
		if origin.controls != nil {
			keys := make([]int32, 0, len(origin.controls.textureControllers))
			for id := range origin.controls.textureControllers {
				keys = append(keys, id)
			}
			slices.Sort(keys)
			for _, id := range keys {
				observe(importID, int(id), -1, false, origin.controls.textureControllers[id])
			}
		}
		if actor := origin.actor; actor != nil && actor.currentActorManager != nil && actor.currentControllerBank != nil {
			bank := actor.currentControllerBank
			keys := make([]int, 0, len(bank.created))
			for id, c := range bank.created {
				if c.kind == "NiTextureTransformController" {
					keys = append(keys, id)
				}
			}
			slices.Sort(keys)
			for _, id := range keys {
				c := bank.created[id]
				var suffix *currentTextureController
				if c.single != nil {
					suffix = c.single.texture
				}
				observe(importID, id, c.owner, true, suffix)
			}
		}
	}
	return out
}
