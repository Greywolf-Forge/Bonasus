// SPDX-License-Identifier: MIT
package nap

func currentSourceAlphaPropertyPayload(p *currentPropertyLifetime) (*NIFAlphaPropertyRaw, error) {
	if err := currentSourcePropertyObjectNETHeader(p); err != nil {
		return nil, err
	}
	if p.kind != "NiAlphaProperty" || p.alpha == nil || p.alpha.current != p {
		return nil, unsupportedCurrent("SOURCE AlphaProperty Save lost its physical payload alias")
	}
	return p.alpha, nil
}

func (s *currentSourceStream) saveAlphaProperty(p *currentPropertyLifetime) error {
	if err := s.savePropertyObjectNET(p); err != nil {
		return err
	}
	v, err := currentSourceAlphaPropertyPayload(p)
	if err != nil {
		return err
	}
	if err := s.saveU16(v.Flags); err != nil {
		return err
	}
	v, err = currentSourceAlphaPropertyPayload(p)
	if err != nil {
		return err
	}
	return s.saveByte(v.Threshold)
}
