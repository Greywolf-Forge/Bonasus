// SPDX-License-Identifier: MIT
package nap

func currentSourcePropertyObjectNETHeader(p *currentPropertyLifetime) error {
	if p == nil || p.terminal || p.retired {
		return unsupportedCurrent("SOURCE Property Register/Save requires its live physical header")
	}
	switch p.kind {
	case "NiMaterialProperty", "NiAlphaProperty", "NiSpecularProperty", "NiDitherProperty",
		"NiWireframeProperty", "NiShadeProperty", "NiZBufferProperty", "NiVertexColorProperty", "NiFogProperty", "NiStencilProperty", "NiTexturingProperty":
		return nil
	default:
		return unsupportedCurrent("SOURCE Property Register/Save reached an unqualified header %s", p.kind)
	}
}

func currentSourcePropertyExtras(p *currentPropertyLifetime) error {
	if err := currentSourcePropertyObjectNETHeader(p); err != nil {
		return err
	}
	v := &p.extras
	if !v.physical || v.legacyHeadMode || v.legacyConverting || v.retiring || v.retired || v.issue != "" {
		return unsupportedCurrent("SOURCE Property ObjectNET needs its actual reached extra array")
	}
	return nil
}

func currentSourceMaterialPayload(p *currentPropertyLifetime) (*NIFMaterialPropertyRaw, error) {
	if err := currentSourcePropertyObjectNETHeader(p); err != nil {
		return nil, err
	}
	if p.kind != "NiMaterialProperty" || p.material == nil || p.material.current != p {
		return nil, unsupportedCurrent("SOURCE Material Save lost its physical payload alias")
	}
	return p.material, nil
}

func (s *currentSourceStream) registerSavePropertyObjectNET(p *currentPropertyLifetime) error {
	if err := currentSourcePropertyObjectNETHeader(p); err != nil {
		return err
	}
	return s.registerSaveObjectNETMembers(&p.extras, &p.controller,
		func() error { return currentSourcePropertyObjectNETHeader(p) },
		func() error { return currentSourcePropertyExtras(p) })
}

func (s *currentSourceStream) savePropertyObjectNET(p *currentPropertyLifetime) error {
	if err := currentSourcePropertyObjectNETHeader(p); err != nil {
		return err
	}
	if err := s.saveInternedName(p.nameOwner, p.namePresent); err != nil {
		return err
	}
	return s.saveObjectNETMembers(&p.extras, &p.controller,
		func() error { return currentSourcePropertyObjectNETHeader(p) },
		func() error { return currentSourcePropertyExtras(p) })
}

func (s *currentSourceStream) saveMaterialProperty(p *currentPropertyLifetime) error {
	if err := s.savePropertyObjectNET(p); err != nil {
		return err
	}
	for field := 0; field < 14; field++ {
		v, err := currentSourceMaterialPayload(p)
		if err != nil {
			return err
		}
		var value float32
		switch field {
		case 0:
			value = v.Ambient.X
		case 1:
			value = v.Ambient.Y
		case 2:
			value = v.Ambient.Z
		case 3:
			value = v.Diffuse.X
		case 4:
			value = v.Diffuse.Y
		case 5:
			value = v.Diffuse.Z
		case 6:
			value = v.Specular.X
		case 7:
			value = v.Specular.Y
		case 8:
			value = v.Specular.Z
		case 9:
			value = v.Emissive.X
		case 10:
			value = v.Emissive.Y
		case 11:
			value = v.Emissive.Z
		case 12:
			value = v.Glossiness
		case 13:
			value = v.Alpha
		}
		if err := s.saveFloat(value); err != nil {
			return err
		}
	}
	return nil
}
