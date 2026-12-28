//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/nap"

func (p *GeometryResidency) SkinCPUProjection() (*nap.SkinCPUProjection, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	return p.skinCPU, nil
}
