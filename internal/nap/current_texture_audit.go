// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
	"slices"
)

type CurrentTextureBindingAudit struct {
	Import, PropertyOrdinal int
	PropertyRecord          int32
}
type CurrentTextureTransformAudit struct {
	Parameters  [8]uint32
	Initialized bool
	Dirty       uint8
	Known       bool

	Matrix []uint32
}
type CurrentTextureDescriptorAudit struct {
	Present   bool
	ShaderID  uint32
	Transform *CurrentTextureTransformAudit
}
type CurrentTexturePropertyAudit struct {
	Ordinal                  int
	Textures, ShaderTextures []CurrentTextureDescriptorAudit
}
type CurrentTextureStateAudit struct {
	Bindings    []CurrentTextureBindingAudit
	Properties  []CurrentTexturePropertyAudit
	Controllers []CurrentTextureControllerAudit
}

func (s *CurrentTree) AuditTextureTransforms() (CurrentTextureStateAudit, error) {
	var out CurrentTextureStateAudit
	if s == nil {
		return out, errors.New("nil CURRENT tree for texture observation")
	}
	ordinals := make(map[*NIFTexturingPropertyRaw]int)
	for importID, origin := range s.imports {
		if origin == nil || origin.controls == nil || origin.controls.Pose == nil {
			continue
		}
		bank := origin.controls.Pose.textures
		records := make([]int32, 0, len(bank))
		for record := range bank {
			records = append(records, record)
		}
		slices.Sort(records)
		for _, record := range records {
			value := bank[record]
			binding := CurrentTextureBindingAudit{Import: importID, PropertyRecord: record, PropertyOrdinal: -1}
			if value != nil {
				ordinal, found := ordinals[value]
				if !found {
					ordinal = len(out.Properties)
					ordinals[value] = ordinal
					row := CurrentTexturePropertyAudit{Ordinal: ordinal}
					if value.Textures != nil {
						row.Textures = make([]CurrentTextureDescriptorAudit, len(value.Textures))
						for i, d := range value.Textures {
							row.Textures[i] = auditCurrentTextureDescriptor(d)
						}
					}
					if value.ShaderTextures != nil {
						row.ShaderTextures = make([]CurrentTextureDescriptorAudit, len(value.ShaderTextures))
						for i, d := range value.ShaderTextures {
							row.ShaderTextures[i] = auditCurrentTextureDescriptor(d.Texture)
							row.ShaderTextures[i].ShaderID = d.ShaderID
						}
					}
					out.Properties = append(out.Properties, row)
				}
				binding.PropertyOrdinal = ordinal
			}
			out.Bindings = append(out.Bindings, binding)
		}
	}
	out.Controllers = s.auditTextureControllers(ordinals, out.Bindings)
	return out, nil
}
func auditCurrentTextureDescriptor(d NIFTextureDescriptorRaw) CurrentTextureDescriptorAudit {
	out := CurrentTextureDescriptorAudit{Present: d.Enabled}
	if !d.Enabled || !d.HasTransform {
		return out
	}
	t := d.Transform.currentTextureValue()
	b := math.Float32bits
	state := CurrentTextureTransformAudit{
		Parameters:  [8]uint32{b(t.Offset.X), b(t.Offset.Y), b(t.Rotation), b(t.Scale.X), b(t.Scale.Y), b(t.Origin.X), b(t.Origin.Y), t.Method},
		Initialized: t.current.initialized, Dirty: t.current.dirty, Known: t.current.known,
	}
	if state.Known {
		state.Matrix = make([]uint32, len(t.current.matrix))
		for i, value := range t.current.matrix {
			state.Matrix[i] = b(value)
		}
	}
	out.Transform = &state
	return out
}
