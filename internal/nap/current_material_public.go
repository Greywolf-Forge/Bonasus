// SPDX-License-Identifier: MIT
package nap

func (r CurrentPropertyReference) SetMaterialAlpha(value float32) error {
	material, err := r.Material()
	if err != nil {
		return err
	}
	material.current.materialRevision++
	material.Alpha = value
	return nil
}
