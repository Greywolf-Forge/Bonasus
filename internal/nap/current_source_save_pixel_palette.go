// SPDX-License-Identifier: MIT
package nap

func (s *currentSourceStream) savePixelPalette(p *CurrentPixelPalette) error {
	if err := p.valid(); err != nil {
		return err
	}
	if err := s.saveByte(p.value.HasAlpha); err != nil {
		return err
	}
	if err := p.valid(); err != nil {
		return err
	}
	if err := s.saveU32(p.count); err != nil {
		return err
	}
	if err := p.valid(); err != nil {
		return err
	}

	n := p.count * 4
	var entries []byte
	if n != 0 {
		allocation := p.allocation
		if allocation == nil || allocation.freed || uint64(n) > allocation.bytes || uint64(n) > uint64(len(allocation.known)) {
			return unsupportedCurrent("SOURCE NiPalette Save reached unknown physical entry bytes")
		}
		entries = allocation.known[:n]
	}

	return s.saveBytes(entries)
}
