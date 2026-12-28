// SPDX-License-Identifier: MIT
package nap

func (p *EffectIssuer) NewCurrentProperty(kind string) (CurrentPropertyReference, error) {
	if p == nil || !p.defaultPropertiesReady {
		return CurrentPropertyReference{}, unsupportedCurrent("generated property needs its initialized process")
	}
	var value *currentPropertyLifetime
	var err error
	switch kind {
	case "NiMaterialProperty", "NiAlphaProperty":
		value, err = newCurrentScalarProperty(p, kind)
	case "NiTexturingProperty":
		value = newCurrentTexturingProperty().current
	case "NiSpecularProperty", "NiStencilProperty", "NiZBufferProperty", "NiVertexColorProperty", "NiShadeProperty":
		value, err = newCurrentPassiveProperty(kind)
	default:
		return CurrentPropertyReference{}, unsupportedCurrent("generated property constructor %s is not qualified", kind)
	}
	if err != nil {
		return CurrentPropertyReference{}, err
	}
	value.issuer = p
	return CurrentPropertyReference{currentPhysicalPropertyRef(value)}, nil
}

func (r CurrentPropertyReference) receiver() (*currentPropertyLifetime, error) {
	p := r.ref.physicalProperty()
	if p == nil || p.terminal || p.retired {
		return nil, unsupportedCurrent("property borrow has no live physical receiver")
	}
	return p, nil
}

func (r CurrentPropertyReference) Material() (*NIFMaterialPropertyRaw, error) {
	p, err := r.receiver()
	if err != nil {
		return nil, err
	}
	if p.material == nil || p.material.current != p {
		return nil, unsupportedCurrent("property borrow is not Material")
	}
	return p.material, nil
}
func (r CurrentPropertyReference) Alpha() (*NIFAlphaPropertyRaw, error) {
	p, err := r.receiver()
	if err != nil {
		return nil, err
	}
	if p.alpha == nil || p.alpha.current != p {
		return nil, unsupportedCurrent("property borrow is not Alpha")
	}
	return p.alpha, nil
}
func (r CurrentPropertyReference) Texturing() (*NIFTexturingPropertyRaw, error) {
	p, err := r.receiver()
	if err != nil {
		return nil, err
	}
	if p.texturing == nil || p.texturing.current != p {
		return nil, unsupportedCurrent("property borrow is not Texturing")
	}
	return p.texturing, nil
}

func (r CurrentPropertyReference) PropertyFlags() (uint16, uint16, error) {
	p, err := r.receiver()
	if err != nil {
		return 0, 0, err
	}
	switch p.kind {
	case "NiAlphaProperty":
		return p.alpha.Flags, 0xffff, nil
	case "NiTexturingProperty", "NiSpecularProperty", "NiStencilProperty", "NiZBufferProperty", "NiVertexColorProperty", "NiShadeProperty":
		return p.flags, p.flagsKnown, nil
	default:
		return 0, 0, unsupportedCurrent("property %s has no qualified flags WORD", p.kind)
	}
}

func (r CurrentPropertyReference) MaskFlags(andMask, orValue uint16) error {
	flags, known, err := r.PropertyFlags()
	if err != nil {
		return err
	}
	p := r.ref.physicalProperty()
	flags = flags&andMask | orValue
	known = known&andMask | ^andMask | orValue
	if p.alpha != nil {
		p.alpha.Flags = flags
	} else {
		p.flags, p.flagsKnown = flags, known
	}
	if p.texturing != nil {

		p.texturing.ApplyMode = uint32(flags>>1) & 7
	}
	return nil
}

func (r CurrentPropertyReference) DeleteUnowned() error {
	return deleteUnownedCurrentProperty(r.ref.physicalProperty())
}
