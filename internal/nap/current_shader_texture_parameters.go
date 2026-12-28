// SPDX-License-Identifier: MIT
package nap

import (
	"reflect"

	"bonasusx5/internal/fxscan"
)

type CurrentShaderTextureObject interface {
	ShaderTextureObjectReady() bool
}

type CurrentShaderTextureOwner interface {
	CheckShaderTextureAccess(*CurrentShaderTechnique) error
	CheckShaderTextureRetirement(*CurrentShaderTechnique) error
	CheckShaderTextureChange(old, next CurrentShaderTextureObject) error
	RetainShaderTexture(CurrentShaderTextureObject)
	ReleaseShaderTexture(CurrentShaderTextureObject)
}

type currentShaderTextureSlot struct {
	known bool
	value CurrentShaderTextureObject
}

type currentShaderTextureBank struct {
	owner   CurrentShaderTextureOwner
	retired bool
	slots   []currentShaderTextureSlot
}

func (e *currentShaderEffect) initializeTextureParameters() {

	if e.textureParameters != nil || e.compiled == nil {
		return
	}
	bank := &currentShaderTextureBank{slots: make([]currentShaderTextureSlot, len(e.compiled.Parameters))}
	for index := range bank.slots {
		bank.slots[index].known = currentShaderTextureNullDefault(e.compiled, index)
	}
	e.textureParameters = bank
}

func currentShaderTextureNullDefault(effect *fxscan.CompiledEffect, index int) bool {
	if effect == nil || index < 0 || index >= len(effect.Parameters) {
		return false
	}
	parameter := effect.Parameters[index]
	if parameter.Flags != 0 || parameter.TypeID < 0 || parameter.TypeID >= len(effect.Types) ||
		parameter.ValueID < 0 || parameter.ValueID >= len(effect.Values) {
		return false
	}
	typ, value := effect.Types[parameter.TypeID], effect.Values[parameter.ValueID]
	if typ.Class != 4 || typ.Type != 5 || typ.Elements != 0 || value.TypeID != parameter.TypeID ||
		len(value.ObjectIDs) != 1 || len(value.Words) != 0 || len(value.Samplers) != 0 {
		return false
	}
	id := value.ObjectIDs[0]
	if id >= effect.ObjectCount {
		return false
	}
	for other, candidate := range effect.Parameters {
		if other != index && candidate.ValueID == parameter.ValueID {
			return false
		}
	}

	for other, candidate := range effect.Values {
		if other == parameter.ValueID {
			continue
		}
		for _, object := range candidate.ObjectIDs {
			if object == id {
				return false
			}
		}
	}
	occurrences := 0
	for _, object := range effect.Objects {
		if object.ObjectID != id {
			continue
		}
		occurrences++
		if object.Payload.Size != 0 || object.Payload.Kind != "null-object" ||
			object.Payload.SHA256 != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
			return false
		}
	}
	if occurrences != 1 {
		return false
	}
	for _, resource := range effect.Resources {
		if resource.ObjectID == id {
			return false
		}
	}
	return true
}

func currentShaderTexturePointer(value any) bool {
	if value == nil {
		return false
	}
	v := reflect.ValueOf(value)
	return v.Kind() == reflect.Pointer && !v.IsNil()
}

func (t *CurrentShaderTechnique) checkTextureOwner(owner CurrentShaderTextureOwner, retirement bool) error {
	if !currentShaderTexturePointer(owner) {
		return unsupportedCurrent("texture parameter owner requires its nonnil renderer pointer")
	}
	if t == nil || t.owner == nil || t.effect == nil || t.owner.compiled != t.effect {
		return unsupportedCurrent("texture parameter access requires its loaded effect owner")
	}
	if retirement {
		return owner.CheckShaderTextureRetirement(t)
	}
	return owner.CheckShaderTextureAccess(t)
}

func (t *CurrentShaderTechnique) textureBank(owner CurrentShaderTextureOwner) (*currentShaderTextureBank, error) {
	bank := t.owner.textureParameters
	if bank == nil {
		return nil, unsupportedCurrent("texture parameters have no loaded object bank")
	}
	if bank.owner != nil && bank.owner != owner {
		return nil, unsupportedCurrent("texture parameters belong to another renderer domain")
	}
	return bank, nil
}

func (bank *currentShaderTextureBank) slot(index int) (*currentShaderTextureSlot, error) {
	if bank.retired {
		return nil, unsupportedCurrent("texture parameters belong to a retired effect bank")
	}
	if index < 0 || index >= len(bank.slots) || !bank.slots[index].known {
		return nil, unsupportedCurrent("texture parameter %d has no qualified loaded texture value", index)
	}
	return &bank.slots[index], nil
}

func (t *CurrentShaderTechnique) SetTexture(owner CurrentShaderTextureOwner, index int, value CurrentShaderTextureObject) error {
	if err := t.checkTextureOwner(owner, false); err != nil {
		return err
	}
	bank, err := t.textureBank(owner)
	if err != nil {
		return err
	}
	slot, err := bank.slot(index)
	if err != nil {
		return err
	}
	if value != nil && (!currentShaderTexturePointer(value) || !value.ShaderTextureObjectReady()) {
		return unsupportedCurrent("SetTexture requires a nonnil ready renderer object or actual NULL")
	}
	old := slot.value
	if err := owner.CheckShaderTextureChange(old, value); err != nil {
		return err
	}
	bank.owner = owner
	slot.value = value
	if value == old {
		return nil
	}
	if value != nil {
		owner.RetainShaderTexture(value)
	}
	if old != nil {
		owner.ReleaseShaderTexture(old)
	}
	return nil
}

func (t *CurrentShaderTechnique) TextureParameterValue(owner CurrentShaderTextureOwner, index int) (CurrentShaderTextureObject, error) {
	if err := t.checkTextureOwner(owner, false); err != nil {
		return nil, err
	}
	bank, err := t.textureBank(owner)
	if err != nil {
		return nil, err
	}
	slot, err := bank.slot(index)
	if err != nil {
		return nil, err
	}
	if slot.value != nil {
		if err := owner.CheckShaderTextureChange(slot.value, nil); err != nil {
			return nil, err
		}
		if !slot.value.ShaderTextureObjectReady() {
			return nil, unsupportedCurrent("texture parameter object has incomplete renderer contents")
		}
	}
	return slot.value, nil
}

func (t *CurrentShaderTechnique) RetireTextures(owner CurrentShaderTextureOwner) error {
	if err := t.checkTextureOwner(owner, true); err != nil {
		return err
	}
	bank, err := t.textureBank(owner)
	if err != nil {
		return err
	}
	if bank.retired {
		return nil
	}
	for _, slot := range bank.slots {
		if slot.value != nil {
			if err := owner.CheckShaderTextureChange(slot.value, nil); err != nil {
				return err
			}
		}
	}
	bank.owner, bank.retired = owner, true
	for index := range bank.slots {
		old := bank.slots[index].value
		bank.slots[index].value = nil
		if old != nil {
			owner.ReleaseShaderTexture(old)
		}
	}
	return nil
}
