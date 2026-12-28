// SPDX-License-Identifier: MIT
package nap

func requireSnapshotPoint3Sampler(p *currentPoint3Interpolator) error {
	if p == nil || !p.life.snapshot || p.life.references != 0 || p.life.terminal ||
		!p.loaded || p.pointKnown != 0x0fff || p.sampled == nil || p.sampled.source == nil ||
		p.data.pendingRetain || p.data.released {
		return unsupportedCurrent("snapshot Point3 lacks its completed detached input")
	}
	source := p.sampled.source
	switch p.life.kind {
	case "NiPoint3Interpolator":
		if p.compact != nil || p.compactData != nil || p.compactBasis != nil ||
			source.compact != nil || p.sampled.compact != nil {
			return unsupportedCurrent("snapshot ordinary Point3 has foreign compact fields")
		}
		data := p.data.Borrow().data
		if data == nil {
			if source.keys != nil || len(source.derived) != 0 || len(source.tcb) != 0 {
				return unsupportedCurrent("snapshot Point3 lost its NULL Data view")
			}
			return nil
		}
		if !data.life.snapshot || data.life.references != 0 || data.life.terminal ||
			data.life.kind != "NiPosData" || !data.loaded || data.pending != nil ||
			source.keys != &data.track {
			return unsupportedCurrent("snapshot Point3 lost its detached PosData alias")
		}
		prepared := data.point3Source
		if prepared == nil {
			if len(data.track.Keys) != 0 || len(source.derived) != 0 || len(source.tcb) != 0 {
				return unsupportedCurrent("snapshot Point3 lacks its completed PosData Fill")
			}
			return nil
		}
		if prepared.keys != &data.track || len(source.derived) != len(prepared.derived) ||
			len(source.tcb) != len(prepared.tcb) ||
			len(source.derived) != 0 && &source.derived[0] != &prepared.derived[0] ||
			len(source.tcb) != 0 && &source.tcb[0] != &prepared.tcb[0] {
			return unsupportedCurrent("snapshot Point3 lost its copied Fill aliases")
		}
	case "NiBSplineCompPoint3Interpolator":
		if p.compact == nil || p.data.Borrow().data != nil || source.compact != p.compact ||
			p.compactDataPending || p.compactBasisPending || p.sampled.compact == nil ||
			p.sampled.compact.data != p.compactData || p.sampled.compact.basis != p.compactBasis {
			return unsupportedCurrent("snapshot compact Point3 lost its copied owner aliases")
		}
		if data := p.compactData; data != nil && (!data.life.snapshot || data.life.references != 0 ||
			data.life.terminal || !data.loaded) {
			return unsupportedCurrent("snapshot compact Point3 retains foreign Data")
		}
		if basis := p.compactBasis; basis != nil && (!basis.life.snapshot || basis.life.references != 0 ||
			basis.life.terminal || !basis.loaded) {
			return unsupportedCurrent("snapshot compact Point3 retains a foreign Basis")
		}
	default:
		return unsupportedCurrent("snapshot Point3 lacks its typed value receiver")
	}
	return nil
}

func (b *currentBlend) requireSnapshotPoint3Input(track *trackBinding) error {
	if track == nil {
		return unsupportedCurrent("snapshot Point3 Blend reached a NULL input view")
	}
	p := track.physicalInput.point3
	if p == nil || track.physicalInput != (currentSequenceReference{point3: p}) ||
		track.sourceInput.point3 != p {
		return unsupportedCurrent("snapshot Point3 Blend lost its copied input identity")
	}
	if err := requireSnapshotPoint3Sampler(p); err != nil {
		return err
	}
	found := false
	for _, slot := range b.slots {
		if slot.track == track {
			if slot.physicalInput.value != track.physicalInput {
				return unsupportedCurrent("snapshot Point3 Blend lost its copied slot/input alias")
			}
			found = true
		}
	}
	if !found || b.count == 1 && (b.cachedPoint3 != p || b.cached != nil || b.cachedScalar != nil) {
		return unsupportedCurrent("snapshot Point3 Blend lost its copied input cache")
	}
	return nil
}
