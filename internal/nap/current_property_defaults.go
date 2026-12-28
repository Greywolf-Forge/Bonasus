// SPDX-License-Identifier: MIT
package nap

import "errors"

const currentPropertySlotCount = 12

var currentPropertyKinds = [currentPropertySlotCount]string{
	"NiAlphaProperty", "NiDitherProperty", "NiFogProperty", "NiMaterialProperty",
	"NiRendererSpecificProperty", "NiShadeProperty", "NiSpecularProperty", "NiStencilProperty",
	"NiTexturingProperty", "NiVertexColorProperty", "NiWireframeProperty", "NiZBufferProperty",
}

func currentPropertyType(kind string) (int, error) {
	for slot, name := range currentPropertyKinds {
		if name == kind {
			return slot, nil
		}
	}
	return 0, unsupportedCurrent("CURRENT property GetType for %s is not qualified", kind)
}

func currentPhysicalPropertyRef(p *currentPropertyLifetime) currentUnitPropertyRef {
	if p == nil {
		return currentUnitPropertyRef{}
	}
	return currentUnitPropertyRef{propertyPointer: p, texturingPointer: p.texturing}
}

func (p *EffectIssuer) initializeCurrentPropertyDefaults() error {
	if p == nil || p.defaultPropertiesReady {
		return errors.New("CURRENT property defaults need a fresh process issuer")
	}
	for slot, kind := range currentPropertyKinds {
		var value *currentPropertyLifetime
		var err error
		switch kind {
		case "NiAlphaProperty", "NiMaterialProperty":
			value, err = newCurrentScalarProperty(p, kind)
		case "NiTexturingProperty":
			value = newCurrentTexturingProperty().current
		case "NiVertexColorProperty", "NiZBufferProperty", "NiSpecularProperty", "NiDitherProperty", "NiWireframeProperty", "NiStencilProperty", "NiShadeProperty", "NiFogProperty":
			value, err = newCurrentPassiveProperty(kind)
		default:

			value = &currentPropertyLifetime{kind: kind, phase: "constructed",
				controllerRef: -1, extras: currentExtraList{physical: true}}
			switch kind {
			case "NiRendererSpecificProperty":

			}
		}
		if err != nil {
			return err
		}
		value.issuer = p
		if err := p.defaultProperties[slot].set(currentPhysicalPropertyRef(value)); err != nil {
			return err
		}
	}
	p.defaultPropertiesReady = true
	return nil
}
