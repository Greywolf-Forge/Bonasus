// SPDX-License-Identifier: MIT
package nap

func (r CurrentPropertyReference) SetMaterialEmissive(value NIFVec3) error {
	material, err := r.Material()
	if err != nil {
		return err
	}
	material.current.materialRevision++
	material.Emissive = value
	return nil
}

func (s *CurrentTree) SetGeometryEmissive(root int, value NIFVec3) error {
	return s.walkUnitAV(root, func(object int, node *plotCurrentAV) error {
		if node.geometry == nil {
			return nil
		}
		material, found, err := s.LocalPropertyReference(object, "NiMaterialProperty")
		if err != nil {
			return err
		}
		if found {
			if err := material.SetMaterialEmissive(value); err != nil {
				return err
			}
		}
		vertex, found, err := s.LocalPropertyReference(object, "NiVertexColorProperty")
		if err != nil {
			return err
		}
		if found {
			return vertex.MaskFlags(0xffc0, 0)
		}
		return nil
	})
}

func (s *CurrentTree) AttachGeometryProperty(root int, property CurrentPropertyReference) error {
	return s.walkUnitAV(root, func(object int, node *plotCurrentAV) error {
		if node.geometry == nil {
			return nil
		}
		return s.AttachPropertyReference(object, property)
	})
}
