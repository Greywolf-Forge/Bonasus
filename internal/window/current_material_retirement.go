//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/nap"

func (p *GeometryResidency) RetireCurrentMaterial(material *nap.NIFMaterialPropertyRaw) error {
	if err := p.check(); err != nil {
		return err
	}
	return nap.RetireColdCurrentMaterial(material)
}
