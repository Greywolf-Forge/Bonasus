// SPDX-License-Identifier: MIT
package nap

import "fmt"

type currentCompactIdentity struct {
	file     *KFFile
	record   int32
	physical any
}
type currentCompactBank struct {
	data  map[currentCompactIdentity]*currentCompactData
	basis map[currentCompactIdentity]*currentCompactBasis

	dataOrder, basisOrder map[currentCompactIdentity]int
	inputOrder            map[any]int
}
type currentCompactCopies struct {
	data    map[*currentCompactData]*currentCompactData
	basis   map[*currentCompactBasis]*currentCompactBasis
	records map[*KFRecord]*KFRecord
	inputs  map[*currentCompactInput]*currentCompactInput
	issue   error
}

func (b *currentCompactBank) link(file *KFFile, source KFSplineSource) *currentCompactInput {
	out := &currentCompactInput{dataRecord: source.Data, basisRecord: source.Basis}
	if file == nil {
		out.basisIssue = unsupportedCurrent("compact input lacks its actual loaded KF namespace")
		out.dataIssue = out.basisIssue
		return out
	}
	if source.Basis >= 0 && int(source.Basis) < len(file.Records) {
		id := currentCompactIdentity{file: file, record: source.Basis}
		record := &file.Records[source.Basis]
		if record.Type != "NiBSplineBasisData" {
			out.basisIssue = unsupportedCurrent("compact spline time read needs basis #%d with layout %s", source.Basis, record.Type)
		} else {
			if b.basis == nil {
				b.basis = make(map[currentCompactIdentity]*currentCompactBasis)
			}
			if b.basis[id] == nil {
				b.basis[id] = newCurrentCompactBasis(record.BasisCount)
			}
			out.basis = b.basis[id]
		}
	}
	if source.Data >= 0 && int(source.Data) < len(file.Records) {
		id := currentCompactIdentity{file: file, record: source.Data}
		record := &file.Records[source.Data]
		if record.Type != "NiBSplineData" {
			out.dataIssue = unsupportedCurrent("compact spline control point read needs data #%d with layout %s", source.Data, record.Type)
		} else {
			if b.data == nil {
				b.data = make(map[currentCompactIdentity]*currentCompactData)
			}
			if b.data[id] == nil {
				b.data[id] = &currentCompactData{source: record}
			}
			out.data = b.data[id]
		}
	}
	return out
}

func (b currentCompactBank) clone(memos ...*currentCompactCopies) (currentCompactBank, *currentCompactCopies) {
	out := currentCompactBank{}
	memo := currentCompactCopyMemo(memos)
	if memo == nil {
		memo = newCurrentCompactCopies()
	}
	if b.data != nil {
		out.data = make(map[currentCompactIdentity]*currentCompactData, len(b.data))
		for id, data := range b.data {
			out.data[memo.identity(id)] = memo.cloneData(data)
		}
	}
	if b.basis != nil {
		out.basis = make(map[currentCompactIdentity]*currentCompactBasis, len(b.basis))
		for id, basis := range b.basis {
			out.basis[memo.identity(id)] = memo.cloneBasis(basis)
		}
	}
	out.dataOrder, out.basisOrder = memo.order(b.dataOrder), memo.order(b.basisOrder)
	return out, memo
}

func (s *currentCompactInput) snapshot(memo *currentCompactCopies) *currentCompactInput {
	if s == nil {
		return nil
	}
	if memo != nil && memo.inputs[s] != nil {
		return memo.inputs[s]
	}
	out := *s
	out.data, out.basis = nil, nil
	if s.basis != nil {
		if memo != nil {
			out.basis = memo.basis[s.basis]
		}
		if out.basis == nil {
			out.basisIssue = unsupportedCurrent("compact snapshot has a foreign physical Basis closure")
		}
	}
	if s.data != nil {
		if memo != nil {
			out.data = memo.data[s.data]
		}
		if out.data == nil {
			out.dataIssue = unsupportedCurrent("compact snapshot has a foreign physical Data closure")
		}
	}

	if memo != nil && (s.data == nil || out.data != nil) && (s.basis == nil || out.basis != nil) {
		if memo.inputs == nil {
			memo.inputs = make(map[*currentCompactInput]*currentCompactInput)
		}
		memo.inputs[s] = &out
	}
	return &out
}

func currentCompactCopyMemo(memos []*currentCompactCopies) *currentCompactCopies {
	if len(memos) != 0 {
		return memos[0]
	}
	return nil
}

type currentKFTransforms map[currentKFInputIdentity]*currentTransformState

func (a *CurrentActor) bindInputCompact(track *trackBinding) error {
	if track == nil {
		return nil
	}
	id := track.sourceInput
	if id.point3 != nil {
		return a.admitPhysicalSequencePoint3(track)
	}
	if id.scalar != nil && id.scalar.compact != nil {
		return a.admitPhysicalSequenceCompactFloat(track, track.scalar == nil)
	}
	if id.constructed || id.file == nil || id.record < 0 || int(id.record) >= len(id.file.Records) {
		return nil
	}
	record := &id.file.Records[id.record]
	switch record.Type {
	case "NiBSplineCompFloatInterpolator":
		if track.scalar == nil {
			return nil
		}
		input := record.Interpolator
		if input == nil || input.Spline == nil {
			return fmt.Errorf("compact Float #%d lacks its loaded fields", id.record)
		}
		if a.floats == nil {
			a.floats = make(currentKFFloats)
		}
		if a.floats[id] == nil {
			source := &currentFloatSource{record: id.record, value: input.Scalar,
				compactPose: input.Spline.Handle == 0xffff, compact: input.Spline}
			a.floats[id] = &currentFloatState{source: source, value: source.value, last: currentBlendUnset,
				compact: a.compacts.link(id.file, input.Spline.KFSplineSource)}
		}
	case "NiBSplineCompPoint3Interpolator":
		if track.point == nil && track.color == nil {
			return nil
		}
		input := record.Interpolator
		if input == nil || input.Spline == nil {
			return fmt.Errorf("compact Point3 #%d lacks its loaded fields", id.record)
		}
		if a.points == nil {
			a.points = make(currentKFPoints)
		}
		if a.points[id] == nil {
			source := &currentPoint3Source{record: id.record, value: input.Point,
				compactPose: input.Spline.Handle == 0xffff, compact: input.Spline}
			a.points[id] = &currentPoint3State{source: source, value: source.value, last: currentBlendUnset,
				compact: a.compacts.link(id.file, input.Spline.KFSplineSource)}
		}
	case "NiBSplineCompTransformInterpolator":
		if track.pose == nil && track.spline == nil {
			return nil
		}
		if record.Compact == nil {
			return fmt.Errorf("compact Transform #%d lacks its loaded fields", id.record)
		}
		if a.transforms == nil {
			a.transforms = make(currentKFTransforms)
		}
		if a.transforms[id] == nil {
			source := &currentTransformSource{record: id.record, pose: record.Compact.Pose, compact: record.Compact}
			a.transforms[id] = &currentTransformState{source: source, value: source.pose, last: currentBlendUnset,
				compact: a.compacts.link(id.file, record.Compact.KFSplineSource)}
		}
	}
	return nil
}

func (p currentKFTransforms) clone(memo *currentCompactCopies, xyz currentXYZSnapshot) currentKFTransforms {
	if p == nil {
		return nil
	}
	out := make(currentKFTransforms, len(p))
	for id, state := range p {
		value := *state
		value.compact = state.compact.snapshot(memo)
		value.xyz = xyz.clone(state.xyz)
		out[id] = &value
	}
	return out
}
