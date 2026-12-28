//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

func (p *GeometryResidency) SetRendererWord3E0(value uint32) error {
	if err := p.check(); err != nil {
		return err
	}
	p.w.sourceRendererClear.storeDepth(value)
	return nil
}

func (p *GeometryResidency) RendererWord3E0() (value uint32, observed bool, err error) {
	if err = p.check(); err != nil {
		return 0, false, err
	}
	return p.w.sourceRendererClear.depthBits, p.w.sourceRendererClear.depthObserved, nil
}

func (p *GeometryResidency) SetRendererWord3E4(value uint32) error {
	if err := p.check(); err != nil {
		return err
	}
	p.w.sourceRendererWord3E4 = value
	p.w.sourceRendererWord3E4Observed = true
	return nil
}

func (p *GeometryResidency) RendererWord3E4() (value uint32, observed bool, err error) {
	if err = p.check(); err != nil {
		return 0, false, err
	}
	return p.w.sourceRendererWord3E4, p.w.sourceRendererWord3E4Observed, nil
}
