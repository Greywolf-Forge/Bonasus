// SPDX-License-Identifier: MIT
package nap

func (p *CurrentPixelData) IncrementSourceRevision() error {
	if err := p.valid(); err != nil {
		return err
	}
	p.sourceRevision++
	return nil
}
