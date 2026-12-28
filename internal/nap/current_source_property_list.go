// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"strings"
)

func (s *currentSourceStream) linkAVProperties(i *CurrentImport, record int, node *plotCurrentAV) error {
	state := node.unitProperties
	if state == nil || !state.physical {
		return errors.New("SOURCE AV property list lacks its constructor")
	}
	if state.linked {
		return nil
	}
	for _, field := range node.record.References {
		if !strings.HasPrefix(field.Role, "property[") {
			continue
		}
		ref := currentUnitPropertyRef{}
		if field.Value != -1 {
			if field.Value < 0 || int(field.Value) >= len(s.records) {
				return errors.New("SOURCE AV property reference is outside the table")
			}
			entry := &s.records[field.Value]
			ref = currentUnitPropertyRef{origin: i, record: field.Value, texturingPointer: entry.texturing, propertyPointer: entry.property}
			if ref.texturingPointer != nil {
				if i.controls == nil || i.controls.Pose == nil {
					return unsupportedCurrent("SOURCE property list needs its existing controls bank")
				}

				if bound := i.controls.Pose.textures[field.Value]; bound != nil && bound != ref.texturingPointer {
					return unsupportedCurrent("SOURCE AV property differs from its pre-bound controls receiver")
				}
			} else if !strings.HasSuffix(entry.kind, "Property") {
				return errors.New("SOURCE AV property list names a non-property record")
			}
			if p := ref.physicalProperty(); p != nil {
				if p.alpha != nil {
					if i.unitAlphas == nil {
						i.unitAlphas = make(map[int32]*NIFAlphaPropertyRaw)
					}
					i.unitAlphas[field.Value] = p.alpha
				}

				if err := retainCurrentProperty(p); err != nil {
					return err
				}
				if err := retainCurrentProperty(p); err != nil {
					return err
				}
			}
		}

		if s.version < 0x04010008 {
			state.local = append(state.local, ref)
		} else {
			state.local = append([]currentUnitPropertyRef{ref}, state.local...)
		}
		if p := ref.physicalProperty(); p != nil {
			if err := releaseCurrentProperty(p); err != nil {
				return err
			}
		}
	}
	state.linked = true
	return nil
}

func releaseCurrentAVProperties(node *plotCurrentAV) error {
	state := node.unitProperties
	if state == nil || !state.physical {
		if state != nil && len(state.local) != 0 {
			return unsupportedCurrent("CURRENT AV terminal property list has no physical owner")
		}
		for _, field := range node.record.References {
			if field.Value >= 0 && strings.HasPrefix(field.Role, "property[") && !node.effectLifetime.sourceBaseDeferred {
				return unsupportedCurrent("CURRENT AV terminal authored property owner is not qualified")
			}
		}
		return nil
	}
	if state.shadowPending != nil {
		return unsupportedCurrent("CURRENT AV property-list destruction must finish its pending Unit shadow material call")
	}
	if state.copyPending != nil {
		return unsupportedCurrent("CURRENT AV property-list destruction must finish its pending copy")
	}
	if err := clearCurrentAVPropertyCells(state); err != nil {
		return err
	}
	state.surface = nil
	state.retired = true
	return nil
}

func clearCurrentAVPropertyCells(state *currentUnitProperties) error {
	if state == nil || !state.physical {
		return unsupportedCurrent("CURRENT property clear lacks physical storage")
	}
	if state.shadowPending != nil {
		return unsupportedCurrent("CURRENT property clear must finish its pending Unit shadow material call")
	}
	if state.mutation != nil {
		return unsupportedCurrent("CURRENT AV property-list destruction must finish its pending temporary")
	}
	for state.releaseIndex < len(state.local) {
		ref := &state.local[state.releaseIndex]
		if ref.generated != nil {
			return unsupportedCurrent("CURRENT AV terminal generated %s owner is not qualified", ref.generated.kind)
		}
		if p := ref.physicalProperty(); p != nil {
			if err := releaseCurrentProperty(p); err != nil {
				return err
			}
		} else if ref.origin != nil {
			return unsupportedCurrent("CURRENT AV terminal %s owner is not qualified", ref.origin.rig.geometry.Walk.Records[ref.record].Type)
		}
		*ref = currentUnitPropertyRef{}
		state.releaseIndex++
	}
	state.local = nil
	return nil
}

func (p *Pose) borrowPhysicalMaterial(id int32, value *NIFMaterialPropertyRaw) {
	if p.materials == nil {
		p.materials = make(map[int32]*NIFMaterialPropertyRaw)
	}
	p.materials[id] = value
	for n := range p.Shapes {
		if p.Shapes[n].materialID == id && p.Shapes[n].Material != nil {
			p.Shapes[n].Material = value
		}
	}
}

func (p *Pose) borrowPhysicalTexture(id int32, value *NIFTexturingPropertyRaw) {
	if p.textures == nil {
		p.textures = make(map[int32]*NIFTexturingPropertyRaw)
	}
	p.textures[id] = value
	for n := range p.Shapes {
		if p.Shapes[n].texturingID == id && p.Shapes[n].Texturing != nil {
			p.Shapes[n].Texturing = value
		}
	}
}

func (s *currentSourceStream) adoptTexturingBank(i *CurrentImport) error {
	if i.controls == nil || i.controls.Pose == nil {
		return nil
	}
	for id, value := range i.controls.Pose.materials {
		if id < 0 || int(id) >= len(s.records) || s.records[id].property == nil || s.records[id].property.material == nil {
			return errors.New("SOURCE controls material bank has no factory pointer")
		}
		if value != s.records[id].property.material {
			return unsupportedCurrent("SOURCE controls did not adopt their material before Instance")
		}
	}
	for id := range i.controls.Pose.textures {
		if id < 0 || int(id) >= len(s.records) || s.records[id].texturing == nil {
			return errors.New("SOURCE controls texture bank has no factory pointer")
		}
		if i.controls.Pose.textures[id] != s.records[id].texturing {
			return unsupportedCurrent("SOURCE typed controls did not adopt their factory bank before Instance")
		}
	}
	return nil
}

func cloneNativeAVProperties(source, target *plotCurrentAV, origin *CurrentImport,
	cloneProperty ...func(*currentPropertyLifetime) (*currentPropertyLifetime, error)) error {
	old := source.unitProperties
	if old == nil {
		return nil
	}
	if !old.physical || old.retired {
		return unsupportedCurrent("native property list has no live physical source")
	}
	state := &currentUnitProperties{physical: true, linked: true}
	target.unitProperties = state
	for _, ref := range old.local {
		if ref.generated != nil {
			return unsupportedCurrent("native property list requires its generated %s copy operator", ref.generated.kind)
		}
		copied := currentUnitPropertyRef{}
		sourceProperty := ref.physicalProperty()
		if sourceProperty != nil {
			var p *currentPropertyLifetime
			var err error
			if len(cloneProperty) != 0 && cloneProperty[0] != nil {
				p, err = cloneProperty[0](sourceProperty)
				if err != nil {
					return err
				}
			} else if ref.texturingPointer != nil {

				if origin.controls == nil || origin.controls.Pose == nil {
					return errors.New("native property list has no cloned controls")
				}
				value := origin.controls.Pose.textures[ref.record]
				if value != nil {
					p = value.current
				}
			} else {
				return unsupportedCurrent("native passive property list needs its actual shared clone map")
			}
			if p == nil || p == sourceProperty || p.kind != sourceProperty.kind {
				return errors.New("native property list did not resolve its typed fresh header")
			}
			if err := retainCurrentProperty(p); err != nil {
				return err
			}
			copied = currentUnitPropertyRef{origin: origin, record: ref.record,
				propertyPointer: p, texturingPointer: p.texturing}
			if err := retainCurrentProperty(p); err != nil {
				return err
			}
			state.local = append([]currentUnitPropertyRef{copied}, state.local...)
			if err := releaseCurrentProperty(p); err != nil {
				return err
			}
		} else if ref.origin != nil {
			return unsupportedCurrent("native property list requires another property-family copy operator")
		} else {

			state.local = append([]currentUnitPropertyRef{{}}, state.local...)
		}
	}
	return nil
}
