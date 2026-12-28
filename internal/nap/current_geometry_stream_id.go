// SPDX-License-Identifier: MIT
package nap

func (p *EffectIssuer) issueGeometryDataID() uint16 {
	p.geometryDataIDMu.Lock()
	defer p.geometryDataIDMu.Unlock()
	id := p.nextGeometryDataID
	p.nextGeometryDataID++
	return id
}

func (d *CurrentGeometryData) issueStreamID() {
	if d.current.issuer != nil {
		d.streamID, d.streamIDKnown = d.current.issuer.issueGeometryDataID(), true
	}
}

func (d *CurrentGeometryData) StreamID() (uint16, error) {
	if d == nil || !d.streamIDKnown {
		return 0, unsupportedCurrent("GeometryData has no constructor-issued WORD+0E")
	}
	return d.streamID, nil
}
func (r CurrentParticleDataReference) StreamID() (uint16, error) {
	if r.object == nil || !r.object.streamIDKnown {
		return 0, unsupportedCurrent("ParticleData has no constructor-issued WORD+0E")
	}
	return r.object.streamID, nil
}
