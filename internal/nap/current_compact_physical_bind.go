// SPDX-License-Identifier: MIT
package nap

func (b *currentCompactBank) linkPhysical(file *KFFile, p *currentTransformInterpolator) *currentCompactInput {
	return b.linkPhysicalOwners(file, p.compact.KFSplineSource, p.compactData, p.compactBasis)
}

func (b *currentCompactBank) linkPhysicalOwners(file *KFFile, raw KFSplineSource, data *currentCompactData, basis *currentCompactBasis) *currentCompactInput {
	out := &currentCompactInput{dataRecord: raw.Data, basisRecord: raw.Basis,
		data: data, basis: basis}
	if data != nil {
		if b.data == nil {
			b.data = make(map[currentCompactIdentity]*currentCompactData)
		}
		id := currentCompactIdentity{file: file, record: int32(data.record), physical: data}
		if b.dataOrder == nil {
			b.dataOrder = make(map[currentCompactIdentity]int)
		}
		if b.dataOrder[id] == 0 {
			b.dataOrder[id] = len(b.dataOrder) + 1
		}
		b.data[id] = data
	}
	if basis != nil {
		if b.basis == nil {
			b.basis = make(map[currentCompactIdentity]*currentCompactBasis)
		}
		id := currentCompactIdentity{file: file, record: int32(basis.record), physical: basis}
		if b.basisOrder == nil {
			b.basisOrder = make(map[currentCompactIdentity]int)
		}
		if b.basisOrder[id] == 0 {
			b.basisOrder[id] = len(b.basisOrder) + 1
		}
		b.basis[id] = basis
	}
	return out
}

func (a *CurrentActor) admitPhysicalSequenceCompact(track *trackBinding, p *currentTransformInterpolator) error {
	if p.life.kind != "NiBSplineCompTransformInterpolator" {
		return unsupportedCurrent("physical compact Transform lacks its qualified derived receiver")
	}
	link := a.compacts.linkPhysical(track.sourceInput.file, p)
	if err := p.preparePhysicalCompactSampler(); err != nil {
		return err
	}

	if p.sampled.compact.data != link.data || p.sampled.compact.basis != link.basis {
		return unsupportedCurrent("physical compact bank disagrees with the existing sampler")
	}
	if a.transforms == nil {
		a.transforms = make(currentKFTransforms)
	}
	a.transforms[track.sourceInput] = p.sampled

	a.compacts.recordPhysicalInput(p)
	return nil
}

func (b *currentCompactBank) recordPhysicalInput(input any) {
	if b.inputOrder == nil {
		b.inputOrder = make(map[any]int)
	}
	if b.inputOrder[input] == 0 {
		b.inputOrder[input] = len(b.inputOrder) + 1
	}
}

func (a *CurrentActor) admitPhysicalSequencePoint3(track *trackBinding) error {
	p, err := physicalSequencePoint3Input(track)
	if err != nil {
		return err
	}
	id := track.sourceInput
	if p.compact == nil {
		return a.points.bindIdentity(id)
	}
	link := a.compacts.linkPhysicalOwners(id.file, p.compact.KFSplineSource, p.compactData, p.compactBasis)
	if err := a.points.bindIdentity(id); err != nil {
		return err
	}
	if p.sampled.compact.data != link.data || p.sampled.compact.basis != link.basis {
		return unsupportedCurrent("physical Point3 bank disagrees with the existing sampler")
	}
	a.compacts.recordPhysicalInput(p)
	return nil
}

func (id currentKFInputIdentity) compactInputPointer() any {
	if id.physical != nil {
		return id.physical
	}
	if id.point3 != nil {
		return id.point3
	}
	if id.scalar != nil {
		return id.scalar
	}
	return nil
}

func (a *CurrentActor) admitPhysicalSequenceCompactFloat(track *trackBinding, fresh bool) error {
	if a == nil {
		return unsupportedCurrent("physical Sequence compact Float lacks its input metadata")
	}
	p, err := physicalSequenceCompactFloatInput(track)
	if err != nil {
		return err
	}
	id := track.sourceInput
	link := a.compacts.linkPhysicalOwners(id.file, p.compact.KFSplineSource, p.compactData, p.compactBasis)
	if err := a.floats.bindIdentity(id); err != nil {
		return err
	}
	if p.floating.compact.data != link.data || p.floating.compact.basis != link.basis {
		return unsupportedCurrent("physical compact Float bank disagrees with the existing sampler")
	}
	if fresh {

		track.scalar = &scalarTrack{source: &p.wire}
	}
	a.compacts.recordPhysicalInput(p)
	return nil
}

func physicalSequenceCompactFloatInput(track *trackBinding) (*currentScalarInterpolator, error) {
	if track == nil {
		return nil, unsupportedCurrent("physical Sequence compact Float lacks its input metadata")
	}
	p := track.physicalInput.scalar
	id := track.sourceInput
	if p == nil || p.life.terminal || p.life.snapshot || !p.loaded || p.scalarKnown != 0x0f ||
		p.compact == nil || p.life.kind != "NiBSplineCompFloatInterpolator" ||
		id.scalar != p || id.record != int32(p.record) {
		return nil, unsupportedCurrent("physical Sequence compact Float has no live completed typed input")
	}
	return p, nil
}
