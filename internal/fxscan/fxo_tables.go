// SPDX-License-Identifier: MIT
package fxscan

import (
	"encoding/binary"
	"fmt"
)

func parseFXO(b []byte) (*CompiledEffect, error) {
	if len(b) < 32 || len(b)%4 != 0 {
		return nil, fmt.Errorf("FXO: truncated or unaligned effect container")
	}
	d := fxReader{b: b, types: map[int]int{}, values: map[fxValueKey]int{}, active: map[fxValueKey]bool{}, names: map[int]string{}, parameters: map[string][]int{}, budget: uint64(len(b)) * 32}
	d.e = CompiledEffect{Schema: "bonasus/fxo-structure/v2", ShaderProfiles: map[string]int{}, Semantics: "unknown; instruction tokens and CTAB declarations are decoded, not executed; preshaders, FXLC, array selection and runtime technique selection are not evaluated"}
	p := d.offset(binary.LittleEndian.Uint32(b[4:8]))
	d.e.TableOffset = p
	pc, tc := d.word(&p), d.word(&p)
	d.e.UnknownHeaderWord, d.e.ObjectCount = d.word(&p), d.word(&p)
	for i, n := 0, d.count(pc, p, 16); i < n && d.err == nil; i++ {
		q := FXParameter{Offset: p}
		to, vo := d.word(&p), d.word(&p)
		q.Flags = d.word(&p)
		ac := d.word(&p)
		q.TypeID = d.typ(d.offset(to))
		q.ValueID = d.value(q.TypeID, d.offset(vo), 0)
		if d.err != nil {
			break
		}
		q.Name = d.e.Types[q.TypeID].Name
		q.Annotations = d.annotations(&p, ac)
		d.parameters[q.Name] = append(d.parameters[q.Name], len(d.e.Parameters))
		d.e.Parameters = append(d.e.Parameters, q)
	}
	for i, n := 0, d.count(tc, p, 12); i < n && d.err == nil; i++ {
		t := FXTechnique{Offset: p}
		nm, ac, pc := d.word(&p), d.word(&p), d.word(&p)
		t.Name = d.name(d.offset(nm))
		t.Annotations = d.annotations(&p, ac)
		for j, n := 0, d.count(pc, p, 12); j < n && d.err == nil; j++ {
			ps := FXPass{Offset: p}
			nm, ac, sc := d.word(&p), d.word(&p), d.word(&p)
			ps.Name = d.name(d.offset(nm))
			ps.Annotations = d.annotations(&p, ac)
			for k, n := 0, d.count(sc, p, 16); k < n && d.err == nil; k++ {
				ps.States = append(ps.States, d.state(&p, 0))
			}
			t.Passes = append(t.Passes, ps)
		}
		d.e.Techniques = append(d.e.Techniques, t)
	}
	sc, rc := d.word(&p), d.word(&p)
	for i, n := 0, d.count(sc, p, 8); i < n && d.err == nil; i++ {
		o := FXObject{Offset: p}
		o.ObjectID = d.word(&p)
		if o.ObjectID >= d.e.ObjectCount {
			d.fail("object blob id %d exceeds count %d", o.ObjectID, d.e.ObjectCount)
			break
		}
		o.Payload = d.blob(&p)
		d.e.Objects = append(d.e.Objects, o)
	}
	for i, n := 0, d.count(rc, p, 24); i < n && d.err == nil; i++ {
		d.resource(&p)
	}
	if d.err == nil && p != len(b) {
		d.fail("%d trailing bytes after resource table", len(b)-p)
	}
	if d.err != nil {
		return nil, d.err
	}
	d.e.EndOffset = p
	d.qualifyObjectsAndAnnotations()
	if d.err != nil {
		return nil, d.err
	}
	return &d.e, nil
}

func (d *fxReader) annotations(p *int, n uint32) []FXAnnotation {
	var a []FXAnnotation
	for i, n := 0, d.count(n, *p, 8); i < n && d.err == nil; i++ {
		x := FXAnnotation{Offset: *p}
		to, vo := d.word(p), d.word(p)
		x.TypeID = d.typ(d.offset(to))
		x.ValueID = d.value(x.TypeID, d.offset(vo), 0)
		if d.err != nil {
			break
		}
		x.Name = d.e.Types[x.TypeID].Name
		a = append(a, x)
	}
	return a
}

func (d *fxReader) payload(off int, size uint32) FXPayload {
	p := FXPayload{Offset: off, Size: size, Kind: "opaque-object-data"}
	b := d.span(off, uint64(size))
	if d.err == nil {
		p.SHA256 = SHA(b)
		if size >= 4 {
			p.FirstWord = fmt.Sprintf("0x%08x", binary.LittleEndian.Uint32(b))
		}
		if size == 0 {
			p.Kind = "null-object"
		}
	}
	return p
}

func (d *fxReader) pres(p *FXPayload) {
	p.preshader, p.preshaderErr = DecodePresProgram(d.span(p.Offset, uint64(p.Size)))
}

func (d *fxReader) blob(p *int) FXPayload {
	n := d.word(p)
	x := d.payload(*p, n)
	padded := (uint64(n) + 3) &^ uint64(3)
	if d.span(*p, padded) != nil {
		*p += int(padded)
	}
	return x
}
func (d *fxReader) shader(p *FXPayload, typ uint32) {
	if p.Size == 0 {
		return
	}
	if p.Size < 4 || p.Size%4 != 0 {
		d.fail("unaligned/truncated shader blob at %d", p.Offset)
		return
	}
	b := d.span(p.Offset, 4)
	if d.err != nil {
		return
	}
	v := binary.LittleEndian.Uint32(b)
	stage, expected := "vs", uint32(0xfffe)
	if typ == 15 {
		stage, expected = "ps", 0xffff
	}
	if v>>16 != expected {
		d.fail("shader type %d conflicts with version token 0x%08x at %d", typ, v, p.Offset)
		return
	}
	program, err := decodeD3D9Shader(d.span(p.Offset, uint64(p.Size)))
	if err != nil {
		d.fail("shader at %d: %v", p.Offset, err)
		return
	}
	program.ContainerOffset = p.Offset

	for _, comment := range program.Comments {
		if comment.Tag == "PRES" {
			embedded := FXPayload{Offset: p.Offset + comment.Offset + 8, Size: uint32(comment.Size - 4)}
			d.pres(&embedded)
			p.preshader, p.preshaderErr = embedded.preshader, embedded.preshaderErr
			break
		}
	}
	for i := range program.ConstantTables {
		for j := range program.ConstantTables[i].Constants {
			c := &program.ConstantTables[i].Constants[j]
			c.EffectParameters = append([]int(nil), d.parameters[c.Name]...)
			c.EffectReference = "unmatched-effect-parameter-name"
			if len(c.EffectParameters) == 1 {
				c.EffectReference = "exact-top-level-name-only; type-and-runtime-binding-unqualified"
			}
			if len(c.EffectParameters) > 1 {
				c.EffectReference = "ambiguous-top-level-name"
			}
		}
	}
	d.e.ProgramStructure.Include(program)
	p.Shader = program
	p.Kind = "shader-token-structure-semantics-unqualified"
	p.ShaderProfile = fmt.Sprintf("%s_%d_%d", stage, (v>>8)&255, v&255)
	d.e.ShaderProfiles[p.ShaderProfile]++
}

func (d *fxReader) resourceState(r FXResource) *FXState {
	if r.TechniqueIndex == ^uint32(0) {
		if uint64(r.Index) >= uint64(len(d.e.Parameters)) {
			d.fail("resource parameter index %d out of bounds", r.Index)
			return nil
		}
		p := d.e.Parameters[r.Index]
		t := d.e.Types[p.TypeID]
		if t.Class != 4 || t.Type < 10 || t.Type > 14 {
			d.fail("resource parameter %d is not a sampler", r.Index)
			return nil
		}
		v := &d.e.Values[p.ValueID]
		e := r.ElementIndex
		if t.Elements == 0 {
			if e != 0 && e != ^uint32(0) {
				d.fail("resource has element %d for nonarray sampler", e)
				return nil
			}
			e = 0
		} else if e == ^uint32(0) || uint64(e) >= uint64(len(v.Samplers)) {
			d.fail("resource sampler element %d out of bounds", e)
			return nil
		}
		if uint64(e) >= uint64(len(v.Samplers)) || uint64(r.StateIndex) >= uint64(len(v.Samplers[e].States)) {
			d.fail("resource sampler state %d out of bounds", r.StateIndex)
			return nil
		}
		return &v.Samplers[e].States[r.StateIndex]
	}
	if uint64(r.TechniqueIndex) >= uint64(len(d.e.Techniques)) {
		d.fail("resource technique index %d out of bounds", r.TechniqueIndex)
		return nil
	}
	t := &d.e.Techniques[r.TechniqueIndex]
	if uint64(r.Index) >= uint64(len(t.Passes)) {
		d.fail("resource pass index %d out of bounds", r.Index)
		return nil
	}
	p := &t.Passes[r.Index]
	if uint64(r.StateIndex) >= uint64(len(p.States)) {
		d.fail("resource pass state %d out of bounds", r.StateIndex)
		return nil
	}
	return &p.States[r.StateIndex]
}

func (d *fxReader) resource(p *int) {
	r := FXResource{Offset: *p}
	r.TechniqueIndex, r.Index, r.ElementIndex = d.word(p), d.word(p), d.word(p)
	r.StateIndex, r.Usage = d.word(p), d.word(p)
	if d.err != nil {
		return
	}
	s := d.resourceState(r)
	if s == nil {
		return
	}
	r.TypeID, r.ValueID = s.TypeID, s.ValueID
	t, v := d.e.Types[s.TypeID], d.e.Values[s.ValueID]
	if len(v.ObjectIDs) > 1 {
		d.fail("resource targets an array-valued state at %d", s.Offset)
		return
	}

	if len(v.ObjectIDs) == 1 {
		r.ObjectID = v.ObjectIDs[0]
	}
	if r.ObjectID >= d.e.ObjectCount {
		d.fail("resource object id %d exceeds count %d", r.ObjectID, d.e.ObjectCount)
		return
	}
	r.Payload = d.blob(p)
	if d.err != nil {
		return
	}
	b := d.span(r.Payload.Offset, uint64(r.Payload.Size))
	switch r.Usage {
	case 0:
		if t.Type == 15 || t.Type == 16 {
			d.shader(&r.Payload, t.Type)
		} else if t.Type >= 1 && t.Type <= 4 {
			r.Payload.Kind = "opaque-FXLC-expression"
			d.pres(&r.Payload)
			d.e.OpaqueExpressions++
		} else {
			d.fail("unsupported usage 0 for type %d at %d", t.Type, r.Offset)
		}
	case 1:
		r.Payload.Kind = "parameter-name-reference"
		r.ReferenceName = d.cstring(b, "resource parameter reference")
	case 2:
		r.Payload.Kind = "opaque-array-selector"
		if len(b) < 12 {
			d.fail("truncated array selector at %d", r.Payload.Offset)
			break
		}
		size := uint64(binary.LittleEndian.Uint32(b))
		if size < 4 || size%4 != 0 || size+8 > uint64(len(b)) {
			d.fail("invalid array selector string_size %d at %d", size, r.Payload.Offset)
			break
		}
		r.ReferenceName = d.cstring(b[4:int(size)+4], "array selector name")

		unknown := binary.LittleEndian.Uint32(b[int(size):])
		r.SelectorUnknown = &unknown
		expr := d.payload(r.Payload.Offset+int(size)+4, uint32(uint64(len(b))-size-4))
		expr.Kind = "opaque-selector-expression"
		d.pres(&expr)
		r.SelectorExpression = &expr
		d.e.OpaqueSelectors++
	default:
		d.fail("unsupported resource usage %d at %d", r.Usage, r.Offset)
	}
	if (r.Usage == 1 || r.Usage == 2) && d.err == nil {
		r.ReferenceParameters = d.parameters[r.ReferenceName]
		if len(r.ReferenceParameters) != 1 {
			d.fail("unsupported unresolved/ambiguous parameter reference %q at %d", r.ReferenceName, r.Offset)
			return
		}
		r.ReferenceStatus = "exact-top-level-name-only"
	}
	s.Resources = append(s.Resources, len(d.e.Resources))
	d.e.Resources = append(d.e.Resources, r)
}

func (d *fxReader) qualifyObjectsAndAnnotations() {

	occurrences := map[uint32][]FXPayload{}
	uses := map[uint32]map[uint32]bool{}
	for _, v := range d.e.Values {
		t := d.e.Types[v.TypeID]
		for _, id := range v.ObjectIDs {
			if uses[id] == nil {
				uses[id] = map[uint32]bool{}
			}
			uses[id][t.Type] = true
		}
	}
	for i := range d.e.Objects {
		o := &d.e.Objects[i]
		if len(uses[o.ObjectID]) == 1 {
			if uses[o.ObjectID][15] {
				d.shader(&o.Payload, 15)
			}
			if uses[o.ObjectID][16] {
				d.shader(&o.Payload, 16)
			}
			if uses[o.ObjectID][4] {
				o.Payload.Kind = "string-object-data"
			}
		}
		occurrences[o.ObjectID] = append(occurrences[o.ObjectID], o.Payload)
	}
	for _, r := range d.e.Resources {
		occurrences[r.ObjectID] = append(occurrences[r.ObjectID], r.Payload)
	}
	resolve := func(a []FXAnnotation) {
		for i := range a {
			x := &a[i]
			t, v := d.e.Types[x.TypeID], d.e.Values[x.ValueID]
			if t.Type != 4 {
				continue
			}
			x.StringStatus = "unresolved-string-object"
			if t.Elements != 0 || len(v.ObjectIDs) != 1 {
				continue
			}
			blobs := occurrences[v.ObjectIDs[0]]
			if len(blobs) != 1 {
				x.StringStatus = "missing-or-multiple-object-occurrences"
				continue
			}
			b := blobs[0]
			if b.Kind != "string-object-data" {
				x.StringStatus = "not-a-string-object-occurrence"
				continue
			}
			if b.Size == 0 {
				continue
			}
			value := d.cstring(d.span(b.Offset, uint64(b.Size)), "annotation string")
			if d.err != nil {
				return
			}
			x.String, x.StringStatus = &value, "decoded-unambiguous-string-object"
		}
	}
	for i := range d.e.Parameters {
		resolve(d.e.Parameters[i].Annotations)
	}
	for i := range d.e.Techniques {
		resolve(d.e.Techniques[i].Annotations)
		for j := range d.e.Techniques[i].Passes {
			resolve(d.e.Techniques[i].Passes[j].Annotations)
		}
	}
}
