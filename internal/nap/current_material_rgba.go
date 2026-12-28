// SPDX-License-Identifier: MIT
package nap

func (r CurrentPropertyReference) SetMaterialRGBA(value NIFVec4) error {
	material, err := r.Material()
	if err != nil {
		return err
	}
	material.Ambient = NIFVec3{X: value.X, Y: value.Y, Z: value.Z}
	material.current.materialRevision++
	material.current.materialRevision++
	material.Diffuse = NIFVec3{X: value.X, Y: value.Y, Z: value.Z}
	material.current.materialRevision++
	material.Emissive = NIFVec3{X: value.X, Y: value.Y, Z: value.Z}
	material.current.materialRevision++
	material.Alpha = value.W
	return nil
}
