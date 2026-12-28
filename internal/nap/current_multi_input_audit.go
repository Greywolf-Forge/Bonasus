// SPDX-License-Identifier: MIT
package nap

import "math"

type CurrentMultiInputState struct {
	Identity, Record int
	Kind             string
	Sampled          bool
	Sampler          int
	Value            [8]uint32
	Valid            *[3]bool
	Last             uint32
	Keys             [3]uint32
	Data, XYZ        int
	Compact          *CurrentMultiCompactState
}
type CurrentMultiDataState struct {
	Record                   int
	Present, Freed, XYZFreed uint8
}
type CurrentMultiXYZState struct{ Cursors [3]int }
type CurrentMultiCompactState struct {
	Time        [2]uint32
	Handles     [3]uint32
	Ranges      [6]uint32
	Data, Basis CurrentCompactLinkAudit
}

type currentMultiInputAudit struct {
	out      *CurrentMultiTargetAudit
	inputs   map[*currentTransformInterpolator]int
	ordered  []*currentTransformInterpolator
	data     map[*currentTransformData]int
	xyz      map[*currentXYZKey]int
	samplers map[*currentTransformState]int
	compact  compactAuditOwners
}

func newCurrentMultiInputAudit(out *CurrentMultiTargetAudit) *currentMultiInputAudit {
	return &currentMultiInputAudit{out: out, inputs: make(map[*currentTransformInterpolator]int),
		data: make(map[*currentTransformData]int), xyz: make(map[*currentXYZKey]int),
		samplers: make(map[*currentTransformState]int), compact: newCompactAuditOwners()}
}
func (a *currentMultiInputAudit) input(p *currentTransformInterpolator) (int, error) {
	if p == nil {
		return -1, nil
	}
	if p.life.terminal || p.life.retired || !p.loaded || p.compactDataPending || p.compactBasisPending {
		return -1, unsupportedCurrent("CURRENT Multi audit input is not a live loaded physical receiver")
	}
	switch p.life.kind {
	case "NiTransformInterpolator", "NiBSplineCompTransformInterpolator":
	default:
		return -1, unsupportedCurrent("CURRENT Multi audit input %s has no qualified retained Transform body", p.life.kind)
	}
	if ordinal, ok := a.inputs[p]; ok {
		return ordinal, nil
	}
	ordinal := len(a.ordered)
	a.inputs[p] = ordinal
	a.ordered = append(a.ordered, p)
	return ordinal, nil
}
func (a *currentMultiInputAudit) namespace(file *KFFile) int {
	if ordinal, ok := a.compact.files[file]; ok {
		return ordinal
	}
	ordinal := len(a.out.Namespaces)
	a.compact.files[file] = ordinal
	row := CurrentCompactNamespaceAudit{Ordinal: ordinal, Missing: file == nil}
	if file != nil {
		row.SourceSHA256 = file.SHA256
		for record := range file.Records {
			p := &file.Records[record]
			a.compact.records[p] = append(a.compact.records[p], CurrentCompactRecordAudit{Namespace: ordinal, Record: int32(record)})
		}
	}
	a.out.Namespaces = append(a.out.Namespaces, row)
	return ordinal
}
func (a *currentMultiInputAudit) slot(slot currentBlendSlot) (CurrentMultiTargetSlotState, error) {
	row := CurrentMultiTargetSlotState{Input: -1, Namespace: -1, Record: -1}
	if slot.physicalInput.pendingRetain {
		return row, unsupportedCurrent("CURRENT Multi audit input has an incomplete owning store")
	}
	ref, track := slot.physicalInput.value.root(), slot.track
	if ref.isNull() && track == nil {
		return row, nil
	}
	p := ref.interpolator
	if p == nil || ref != (currentSourceRootReference{interpolator: p}) || track == nil || track.physicalInput.root() != ref ||
		track.sourceInput.physical != p || track.sourceInput.record != int32(p.record) || track.sourceInput.constructed || track.sourceInput.current != nil ||
		track.sourceInput.scalar != nil || track.sourceInput.point3 != nil || track.sourceInput.file == nil ||
		p.record < 0 || p.record >= len(track.sourceInput.file.Records) {
		return row, unsupportedCurrent("CURRENT Multi audit input lacks its matching physical KF receiver/provenance")
	}
	var err error
	row.Input, err = a.input(p)
	if err != nil {
		return row, err
	}
	row.Namespace, row.Record = a.namespace(track.sourceInput.file), track.sourceInput.record
	return row, nil
}

func (a *currentMultiInputAudit) finish() error {
	for _, p := range a.ordered {
		if data := p.compactData; data != nil {
			if _, ok := a.compact.data[data]; !ok {
				a.compact.data[data] = len(a.compact.data)
			}
		}
		if basis := p.compactBasis; basis != nil {
			if _, ok := a.compact.basis[basis]; !ok {
				a.compact.basis[basis] = len(a.compact.basis)
			}
		}
	}
	for ordinal, p := range a.ordered {
		row := CurrentMultiInputState{Identity: ordinal, Record: p.record, Kind: p.life.kind, Sampled: p.sampled != nil,
			Sampler: -1, Last: math.Float32bits(p.last), Keys: p.retainedTransformKeys(), Data: -1, XYZ: -1}
		pose := p.retainedTransformPose()
		for j, value := range currentTransformPoseValues(pose) {
			row.Value[j] = math.Float32bits(value)
		}
		if pose.Valid != nil {
			valid := *pose.Valid
			row.Valid = &valid
		}
		if data := p.data; data != nil {
			if data.life.terminal || data.life.retired || !data.loaded || data.pending != nil {
				return unsupportedCurrent("CURRENT Multi audit input has no live loaded TransformData")
			}
			index, ok := a.data[data]
			if !ok {
				index = len(a.out.Data)
				a.data[data] = index
				a.out.Data = append(a.out.Data, CurrentMultiDataState{Record: data.record, Present: data.present, Freed: data.freed, XYZFreed: data.xyzFreed})
			}
			row.Data = index
		}
		if state := p.sampled; state != nil {
			row.Last = math.Float32bits(state.last)
			index, ok := a.samplers[state]
			if !ok {
				index = len(a.samplers)
				a.samplers[state] = index
			}
			row.Sampler = index
			if state.source == nil {
				return unsupportedCurrent("CURRENT Multi audit sampled input lost its prepared source view")
			}
			if xyz := state.xyz; xyz != nil {
				index, ok := a.xyz[xyz]
				if !ok {
					index = len(a.out.XYZ)
					a.xyz[xyz] = index
					a.out.XYZ = append(a.out.XYZ, CurrentMultiXYZState{Cursors: xyz.cursors})
				}
				row.XYZ = index
			}
		}
		if p.compact != nil {
			if p.life.kind != "NiBSplineCompTransformInterpolator" || p.data != nil {
				return unsupportedCurrent("CURRENT Multi audit compact input lost its typed physical members")
			}
			compact, err := a.compactState(p)
			if err != nil {
				return err
			}
			row.Compact = compact
		} else {
			if p.life.kind != "NiTransformInterpolator" || p.compactData != nil || p.compactBasis != nil ||
				p.sampled != nil && (p.sampled.compact != nil || p.sampled.source.compact != nil) {
				return unsupportedCurrent("CURRENT Multi audit ordinary input has a foreign compact body")
			}
			if state := p.sampled; state != nil {
				var data *KFCurve
				if p.data != nil {
					data = &p.data.value
				}
				if state.source.data != data {
					return unsupportedCurrent("CURRENT Multi audit sampler lost its actual TransformData")
				}
			}
		}
		a.out.Inputs = append(a.out.Inputs, row)
	}
	return nil
}
func (a *currentMultiInputAudit) compactState(p *currentTransformInterpolator) (*CurrentMultiCompactState, error) {
	raw := p.compact
	row := &CurrentMultiCompactState{Time: [2]uint32{math.Float32bits(raw.Start), math.Float32bits(raw.Stop)},
		Handles: raw.Handles}
	for j, value := range raw.Ranges {
		row.Ranges[j] = math.Float32bits(value)
	}

	link := &currentCompactInput{dataRecord: raw.Data, basisRecord: raw.Basis, data: p.compactData, basis: p.compactBasis}
	if state := p.sampled; state != nil {
		if state.compact == nil || state.compact.data != p.compactData || state.compact.basis != p.compactBasis ||
			state.source == nil || state.source.compact != raw {
			return nil, unsupportedCurrent("CURRENT Multi audit compact sampler lost its actual Data/Basis aliases")
		}
		link = state.compact
	}
	row.Data, row.Basis = compactAuditLink(link, false, a.compact), compactAuditLink(link, true, a.compact)
	if value := p.compactData; value != nil {
		if value.life.terminal || value.life.retired || !value.loaded {
			return nil, unsupportedCurrent("CURRENT Multi audit compact Data is not live and loaded")
		}
		ordinal := a.compact.data[value]
		if ordinal == len(a.out.CompactData) {
			data := CurrentCompactDataAudit{Ordinal: ordinal, Source: "foreign"}
			switch {
			case value.source == nil:
				data.Source = "null"
			case len(a.compact.records[value.source]) != 0:
				data.Source = "loaded"
				data.SourceRecords = append([]CurrentCompactRecordAudit(nil), a.compact.records[value.source]...)
			default:
				index, ok := a.compact.foreignSource[value.source]
				if !ok {
					index = len(a.compact.foreignSource)
					a.compact.foreignSource[value.source] = index
				}
				data.SourceForeignOrdinal = &index
			}
			a.out.CompactData = append(a.out.CompactData, data)
		}
	}
	if value := p.compactBasis; value != nil {
		if value.life.terminal || value.life.retired || !value.loaded {
			return nil, unsupportedCurrent("CURRENT Multi audit compact Basis is not live and loaded")
		}
		ordinal := a.compact.basis[value]
		if ordinal == len(a.out.Bases) {
			basis := CurrentCompactBasisAudit{Ordinal: ordinal, Known: value.known}
			for j, word := range value.words {
				if value.known&(1<<j) != 0 {
					copy := word
					basis.Words[j] = &copy
				}
			}
			a.out.Bases = append(a.out.Bases, basis)
		}
	}
	return row, nil
}
