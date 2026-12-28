//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/nap"

func (p *GeometryResidency) ShaderMaximumVertexStreams() (uint32, error) {
	if err := p.check(); err != nil {
		return 0, err
	}
	limits, err := p.w.VertexInputLimits()
	if err != nil {
		return 0, err
	}
	return limits.MaximumBindings, nil
}

var _ nap.CurrentShaderDeclarationBackend = (*GeometryResidency)(nil)
