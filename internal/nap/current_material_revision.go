// SPDX-License-Identifier: MIT
package nap

func (r CurrentPropertyReference) AdvanceMaterialRevision() error {
	material, err := r.Material()
	if err != nil {
		return err
	}
	material.current.materialRevision++
	return nil
}
