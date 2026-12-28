// SPDX-License-Identifier: MIT
package nap

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"sort"
)

type CurrentCompactNamespaceAudit struct {
	Ordinal      int
	SourceSHA256 string
	Missing      bool
	Anchors      []string
}
type CurrentCompactOwnerBindingAudit struct {
	Namespace int
	Record    int32
	Owner     *int
}
type CurrentCompactBasisAudit struct {
	Ordinal int
	Known   uint8

	Words [8]*uint32
}
type CurrentCompactRecordAudit struct {
	Namespace int
	Record    int32
}
type CurrentCompactDataAudit struct {
	Ordinal              int
	Source               string
	SourceRecords        []CurrentCompactRecordAudit
	SourceForeignOrdinal *int
}
type CurrentCompactLinkAudit struct {
	Record         *int32
	State          string
	Owner          *int
	Issue          string
	ForeignOrdinal *int
}
type CurrentCompactInputAudit struct {
	Namespace     int
	Record        int32
	Constructed   bool
	MorphTarget   uint32
	Kind          string
	Ordinal       int
	Last          uint32
	Value         []uint32
	Valid         *[3]bool
	SourcePresent bool
	Handles       []uint32
	Time          []uint32
	Ranges        []uint32
	Data, Basis   CurrentCompactLinkAudit
}
type CurrentCompactStateAudit struct {
	Namespaces                  []CurrentCompactNamespaceAudit
	DataBindings, BasisBindings []CurrentCompactOwnerBindingAudit
	Data                        []CurrentCompactDataAudit
	Bases                       []CurrentCompactBasisAudit
	Inputs                      []CurrentCompactInputAudit
}

type compactAuditInput struct {
	id       currentKFInputIdentity
	physical any
	link     *currentCompactInput
	row      CurrentCompactInputAudit
}
type compactAuditNamespace struct {
	file        *KFFile
	anchors     []string
	data, basis []currentCompactIdentity
	inputs      []compactAuditInput
	signature   string
}
type compactAuditOwners struct {
	data          map[*currentCompactData]int
	basis         map[*currentCompactBasis]int
	input         map[any]int
	files         map[*KFFile]int
	records       map[*KFRecord][]CurrentCompactRecordAudit
	foreignData   map[*currentCompactData]int
	foreignBasis  map[*currentCompactBasis]int
	foreignSource map[*KFRecord]int
}

func newCompactAuditOwners() compactAuditOwners {
	return compactAuditOwners{
		data: make(map[*currentCompactData]int), basis: make(map[*currentCompactBasis]int),
		input: make(map[any]int), files: make(map[*KFFile]int),
		records:     make(map[*KFRecord][]CurrentCompactRecordAudit),
		foreignData: make(map[*currentCompactData]int), foreignBasis: make(map[*currentCompactBasis]int),
		foreignSource: make(map[*KFRecord]int),
	}
}

func (a *CurrentActor) CompactState() CurrentCompactStateAudit {
	return a.compactState(true)
}

func (a *CurrentActor) compactState(includePublicationAnchors bool) CurrentCompactStateAudit {
	var out CurrentCompactStateAudit
	if a == nil {
		return out
	}
	byFile := make(map[*KFFile]*compactAuditNamespace)
	get := func(file *KFFile) *compactAuditNamespace {
		if n := byFile[file]; n != nil {
			return n
		}
		n := &compactAuditNamespace{file: file}
		byFile[file] = n
		return n
	}
	for id := range a.compacts.data {
		n := get(id.file)
		n.data = append(n.data, id)
	}
	for id := range a.compacts.basis {
		n := get(id.file)
		n.basis = append(n.basis, id)
	}
	appendInput := func(id currentKFInputIdentity, physical any, link *currentCompactInput, row CurrentCompactInputAudit) {
		row.Record, row.Constructed, row.MorphTarget = id.record, id.constructed, id.morphTarget
		n := get(id.file)
		n.inputs = append(n.inputs, compactAuditInput{id, physical, link, row})
	}
	bits := math.Float32bits
	for id, s := range a.floats {
		if s == nil || (s.compact == nil && (s.source == nil || s.source.compact == nil)) {
			continue
		}
		row := CurrentCompactInputAudit{Kind: "Float", Last: bits(s.last), Value: []uint32{bits(s.value)}}
		if s.source != nil && s.source.compact != nil {
			raw := s.source.compact
			row.SourcePresent = true
			row.Handles = []uint32{raw.Handle}
			row.Time = []uint32{bits(raw.Start), bits(raw.Stop)}
			row.Ranges = []uint32{bits(raw.Bias), bits(raw.Multiplier)}
		}
		appendInput(id, s, s.compact, row)
	}
	for id, s := range a.points {
		if s == nil || (s.compact == nil && (s.source == nil || s.source.compact == nil)) {
			continue
		}
		row := CurrentCompactInputAudit{Kind: "Point3", Last: bits(s.last)}
		for _, v := range s.value {
			row.Value = append(row.Value, bits(v))
		}
		if s.source != nil && s.source.compact != nil {
			raw := s.source.compact
			row.SourcePresent = true
			row.Handles = []uint32{raw.Handle}
			row.Time = []uint32{bits(raw.Start), bits(raw.Stop)}
			row.Ranges = []uint32{bits(raw.Bias), bits(raw.Multiplier)}
		}
		appendInput(id, s, s.compact, row)
	}
	for id, s := range a.transforms {
		if s == nil || (s.compact == nil && (s.source == nil || s.source.compact == nil)) {
			continue
		}
		row := CurrentCompactInputAudit{Kind: "Transform", Last: bits(s.last)}
		for _, v := range s.value.Translation {
			row.Value = append(row.Value, bits(v))
		}
		for _, v := range s.value.Rotation {
			row.Value = append(row.Value, bits(v))
		}
		row.Value = append(row.Value, bits(s.value.Scale))
		if s.value.Valid != nil {
			value := *s.value.Valid
			row.Valid = &value
		}
		if s.source != nil && s.source.compact != nil {
			raw := s.source.compact
			row.SourcePresent = true
			row.Handles = append([]uint32(nil), raw.Handles[:]...)
			row.Time = []uint32{bits(raw.Start), bits(raw.Stop)}
			for _, v := range raw.Ranges {
				row.Ranges = append(row.Ranges, bits(v))
			}
		}
		appendInput(id, s, s.compact, row)
	}

	anchor := func(file *KFFile, label string) {
		if n := byFile[file]; n != nil {
			n.anchors = append(n.anchors, label)
		}
	}
	sequence := func(s *currentActorSequence, label string) {
		if s == nil {
			return
		}
		if s.clip != nil {
			anchor(s.clip.source, label+"/clip")
		}
		for slot, b := range s.bindings {
			if b.track != nil {
				anchor(b.track.sourceInput.file, fmt.Sprintf("%s/binding/%08d", label, slot))
			}
		}
	}
	if manager := a.currentActorManager; manager != nil {
		for slot, s := range manager.sequences {
			sequence(s, fmt.Sprintf("sequence/%08d", slot))
		}
	}
	sequence(&a.currentActorSequence, "embedded")

	if manager := a.currentActorManager; manager != nil && manager.currentControllerBank != nil {
		controllers := make([]int, 0, len(manager.controllers))
		for id := range manager.controllers {
			controllers = append(controllers, id)
		}
		sort.Ints(controllers)
		for _, id := range controllers {
			c := manager.controllers[id]
			if c == nil {
				continue
			}
			for slot, t := range c.targets {
				label := fmt.Sprintf("controller/%020d/target/%08d", id, slot)
				if t.track != nil {
					anchor(t.track.sourceInput.file, label+"/track")
				}
				if includePublicationAnchors && t.blend != nil {
					for index, s := range t.blend.slots {
						if s.track != nil {
							anchor(s.track.sourceInput.file, fmt.Sprintf("%s/blend/%08d", label, index))
						}
					}
				}
			}
		}
	}
	namespaces := make([]*compactAuditNamespace, 0, len(byFile))
	for _, n := range byFile {
		sort.Strings(n.anchors)

		sort.Slice(n.data, func(i, j int) bool {
			if n.data[i].record != n.data[j].record {
				return n.data[i].record < n.data[j].record
			}
			return a.compacts.dataOrder[n.data[i]] < a.compacts.dataOrder[n.data[j]]
		})
		sort.Slice(n.basis, func(i, j int) bool {
			if n.basis[i].record != n.basis[j].record {
				return n.basis[i].record < n.basis[j].record
			}
			return a.compacts.basisOrder[n.basis[i]] < a.compacts.basisOrder[n.basis[j]]
		})
		sort.Slice(n.inputs, func(i, j int) bool {
			x, y := n.inputs[i], n.inputs[j]
			if x.id.record != y.id.record {
				return x.id.record < y.id.record
			}
			if x.id.constructed != y.id.constructed {
				return !x.id.constructed
			}
			if x.id.morphTarget != y.id.morphTarget {
				return x.id.morphTarget < y.id.morphTarget
			}
			if x.row.Kind != y.row.Kind {
				return x.row.Kind < y.row.Kind
			}
			return a.compacts.inputOrder[x.id.compactInputPointer()] < a.compacts.inputOrder[y.id.compactInputPointer()]
		})

		var local CurrentCompactStateAudit
		a.appendCompactAudit(&local, n, 0, newCompactAuditOwners())
		wire, _ := json.Marshal(local)
		n.signature = string(wire)
		namespaces = append(namespaces, n)
	}
	a.compactAuditNamespaceKeys(namespaces)
	sort.Slice(namespaces, func(i, j int) bool {
		x, y := namespaces[i], namespaces[j]
		if len(x.anchors) != 0 && len(y.anchors) == 0 {
			return true
		}
		if len(x.anchors) == 0 && len(y.anchors) != 0 {
			return false
		}

		return x.signature < y.signature
	})
	owners := newCompactAuditOwners()

	for index, n := range namespaces {
		owners.indexFile(n.file, index)
	}
	for _, n := range namespaces {
		for _, id := range n.data {
			if value := a.compacts.data[id]; value != nil {
				if _, ok := owners.data[value]; !ok {
					owners.data[value] = len(owners.data)
				}
			}
		}
		for _, id := range n.basis {
			if value := a.compacts.basis[id]; value != nil {
				if _, ok := owners.basis[value]; !ok {
					owners.basis[value] = len(owners.basis)
				}
			}
		}
	}
	for ordinal, n := range namespaces {
		a.appendCompactAudit(&out, n, ordinal, owners)
	}
	return out
}

func (a *CurrentActor) appendCompactAudit(out *CurrentCompactStateAudit, n *compactAuditNamespace, namespace int, owners compactAuditOwners) {
	if _, known := owners.files[n.file]; !known {
		owners.indexFile(n.file, namespace)
	}
	meta := CurrentCompactNamespaceAudit{Ordinal: namespace, Missing: n.file == nil, Anchors: append([]string(nil), n.anchors...)}
	if n.file != nil {
		meta.SourceSHA256 = n.file.SHA256
	}
	out.Namespaces = append(out.Namespaces, meta)

	for _, id := range n.data {
		if value := a.compacts.data[id]; value != nil {
			if _, ok := owners.data[value]; !ok {
				owners.data[value] = len(owners.data)
			}
		}
	}
	for _, id := range n.basis {
		if value := a.compacts.basis[id]; value != nil {
			if _, ok := owners.basis[value]; !ok {
				owners.basis[value] = len(owners.basis)
			}
		}
	}
	for _, id := range n.data {
		row := CurrentCompactOwnerBindingAudit{Namespace: namespace, Record: id.record}
		if value := a.compacts.data[id]; value != nil {
			ordinal := owners.data[value]
			row.Owner = &ordinal
			if ordinal == len(out.Data) {
				state := CurrentCompactDataAudit{Ordinal: ordinal, Source: "foreign"}
				switch {
				case value.source == nil:
					state.Source = "null"
				case len(owners.records[value.source]) != 0:
					state.Source = "loaded"
					state.SourceRecords = append([]CurrentCompactRecordAudit(nil), owners.records[value.source]...)
				default:
					index, ok := owners.foreignSource[value.source]
					if !ok {
						index = len(owners.foreignSource)
						owners.foreignSource[value.source] = index
					}
					state.SourceForeignOrdinal = &index
				}
				out.Data = append(out.Data, state)
			}
		}
		out.DataBindings = append(out.DataBindings, row)
	}
	for _, id := range n.basis {
		row := CurrentCompactOwnerBindingAudit{Namespace: namespace, Record: id.record}
		if value := a.compacts.basis[id]; value != nil {
			ordinal := owners.basis[value]
			row.Owner = &ordinal
			if ordinal == len(out.Bases) {
				state := CurrentCompactBasisAudit{Ordinal: ordinal, Known: value.known}
				for index, word := range value.words {
					if value.known&(1<<index) != 0 {
						copy := word
						state.Words[index] = &copy
					}
				}
				out.Bases = append(out.Bases, state)
			}
		}
		out.BasisBindings = append(out.BasisBindings, row)
	}
	for _, input := range n.inputs {
		row := input.row
		row.Namespace = namespace
		ordinal, ok := owners.input[input.physical]
		if !ok {
			ordinal = len(owners.input)
			owners.input[input.physical] = ordinal
		}
		row.Ordinal = ordinal
		row.Data = compactAuditLink(input.link, false, owners)
		row.Basis = compactAuditLink(input.link, true, owners)
		out.Inputs = append(out.Inputs, row)
	}
}
func compactAuditLink(input *currentCompactInput, basis bool, owners compactAuditOwners) CurrentCompactLinkAudit {
	row := CurrentCompactLinkAudit{State: "not-linked"}
	if input == nil {
		return row
	}
	record, issue := input.dataRecord, input.dataIssue
	present := input.data != nil
	ordinal, retained := owners.data[input.data]
	if basis {
		record, issue = input.basisRecord, input.basisIssue
		present = input.basis != nil
		ordinal, retained = owners.basis[input.basis]
	}
	row.Record = &record
	if issue != nil {
		row.Issue = issue.Error()
	}
	switch {
	case present && retained:
		row.State = "retained"
		row.Owner = &ordinal
	case present:
		row.State = "foreign"
		var index int
		var ok bool
		if basis {
			index, ok = owners.foreignBasis[input.basis]
			if !ok {
				index = len(owners.foreignBasis)
				owners.foreignBasis[input.basis] = index
			}
		} else {
			index, ok = owners.foreignData[input.data]
			if !ok {
				index = len(owners.foreignData)
				owners.foreignData[input.data] = index
			}
		}
		row.ForeignOrdinal = &index
	case issue != nil:
		row.State = "unresolved"
	case record == -1:
		row.State = "null"
	default:
		row.State = "unresolved"
	}
	return row
}

func (a *CurrentActor) compactAuditNamespaceKeys(namespaces []*compactAuditNamespace) {
	type use struct {
		Local       string
		Kind        string
		Record      int32
		Constructed bool
		MorphTarget uint32
		Admission   int `json:",omitempty"`
	}
	locals := make(map[*KFFile]string, len(namespaces))
	for _, n := range namespaces {
		locals[n.file] = fmt.Sprintf("%x", sha256.Sum256([]byte(n.signature)))
	}
	uses := make(map[any][]string)
	add := func(pointer any, file *KFFile, kind string, record int32, constructed bool, morph uint32, admission int) {
		wire, _ := json.Marshal(use{locals[file], kind, record, constructed, morph, admission})
		uses[pointer] = append(uses[pointer], string(wire))
	}

	type recordRef struct {
		file   *KFFile
		record int32
	}
	records := make(map[*KFRecord][]recordRef)
	described := make(map[*KFRecord]bool)
	for _, n := range namespaces {
		if n.file != nil {
			for record := range n.file.Records {
				p := &n.file.Records[record]
				records[p] = append(records[p], recordRef{n.file, int32(record)})
			}
		}
	}
	for _, n := range namespaces {
		for _, id := range n.data {
			value := a.compacts.data[id]
			if value != nil {
				add(value, n.file, "DataOwner", id.record, false, 0, a.compacts.dataOrder[id])
				if value.source != nil {
					add(value.source, n.file, "DataSource", id.record, false, 0, a.compacts.dataOrder[id])
					if !described[value.source] {
						described[value.source] = true
						for _, ref := range records[value.source] {
							add(value.source, ref.file, "LoadedRecord", ref.record, false, 0, 0)
						}
					}
				}
			}
		}
		for _, id := range n.basis {
			if value := a.compacts.basis[id]; value != nil {
				add(value, n.file, "BasisOwner", id.record, false, 0, a.compacts.basisOrder[id])
			}
		}
		for _, input := range n.inputs {
			if input.link == nil {
				continue
			}
			if input.link.data != nil {
				add(input.link.data, n.file, input.row.Kind+"/Data", input.id.record, input.id.constructed, input.id.morphTarget, a.compacts.inputOrder[input.id.compactInputPointer()])
			}
			if input.link.basis != nil {
				add(input.link.basis, n.file, input.row.Kind+"/Basis", input.id.record, input.id.constructed, input.id.morphTarget, a.compacts.inputOrder[input.id.compactInputPointer()])
			}
		}
	}
	for pointer := range uses {
		sort.Strings(uses[pointer])
	}
	for _, n := range namespaces {
		var links [][]string
		for _, id := range n.data {
			if value := a.compacts.data[id]; value != nil {
				links = append(links, uses[value], uses[value.source])
			} else {
				links = append(links, nil, nil)
			}
		}
		for _, id := range n.basis {
			links = append(links, uses[a.compacts.basis[id]])
		}
		for _, input := range n.inputs {
			if input.link == nil {
				links = append(links, nil, nil)
			} else {
				links = append(links, uses[input.link.data], uses[input.link.basis])
			}
		}
		wire, _ := json.Marshal(struct {
			Local string
			Links [][]string
		}{n.signature, links})
		n.signature = string(wire)
	}
}
func (owners compactAuditOwners) indexFile(file *KFFile, namespace int) {
	owners.files[file] = namespace
	if file == nil {
		return
	}
	for record := range file.Records {
		p := &file.Records[record]
		owners.records[p] = append(owners.records[p], CurrentCompactRecordAudit{namespace, int32(record)})
	}
}
