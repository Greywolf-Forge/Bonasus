// SPDX-License-Identifier: MIT
package nap

func (r CurrentPropertyReference) InitializeGeneratedTrailMaterial() error {
	material, err := r.Material()
	if err != nil {
		return err
	}
	p := material.current
	if p.issuer == nil {
		return unsupportedCurrent("trail Material lacks its physical process globals")
	}
	if err := r.SetMaterialAlpha(1); err != nil {
		return err
	}
	store := func(target *NIFVec3) {
		value := p.issuer.ConstructionProfile().TrailColor
		target.X, target.Y, target.Z = value.X, value.Y, value.Z
		p.materialRevision++
	}
	store(&material.Emissive)
	store(&material.Diffuse)
	store(&material.Ambient)
	return nil
}
