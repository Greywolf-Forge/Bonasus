// SPDX-License-Identifier: MIT
package fxscan

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"unicode/utf8"
)

type CompiledEffect struct {
	ProgramStructure  D3D9Inventory  `json:"program_structure"`
	Schema            string         `json:"schema"`
	TableOffset       int            `json:"table_offset"`
	UnknownHeaderWord uint32         `json:"unknown_header_word"`
	ObjectCount       uint32         `json:"object_count"`
	Parameters        []FXParameter  `json:"parameters"`
	Techniques        []FXTechnique  `json:"techniques"`
	Types             []FXType       `json:"types"`
	Values            []FXValue      `json:"values"`
	Objects           []FXObject     `json:"object_occurrences"`
	Resources         []FXResource   `json:"resources"`
	EndOffset         int            `json:"end_offset"`
	OpaqueExpressions int            `json:"opaque_expressions"`
	OpaqueSelectors   int            `json:"opaque_selectors"`
	ShaderProfiles    map[string]int `json:"shader_version_tokens"`
	Semantics         string         `json:"semantics"`
}

type FXType struct {
	Offset    int    `json:"offset"`
	Type      uint32 `json:"type"`
	TypeName  string `json:"type_name"`
	Class     uint32 `json:"class"`
	ClassName string `json:"class_name"`
	Name      string `json:"name"`
	Semantic  string `json:"semantic,omitempty"`
	Elements  uint32 `json:"elements"`
	Rows      uint32 `json:"rows,omitempty"`
	Columns   uint32 `json:"columns,omitempty"`
}

type FXValue struct {
	Offset    int         `json:"offset"`
	TypeID    int         `json:"type_id"`
	Words     []uint32    `json:"words,omitempty"`
	ObjectIDs []uint32    `json:"object_ids,omitempty"`
	Samplers  []FXSampler `json:"samplers,omitempty"`
}
type FXSampler struct {
	Offset int       `json:"offset"`
	States []FXState `json:"states"`
}
type FXState struct {
	Offset    int    `json:"offset"`
	Operation uint32 `json:"operation"`
	Index     uint32 `json:"index"`
	Name      string `json:"name"`
	Category  string `json:"category"`
	TypeID    int    `json:"type_id"`
	ValueID   int    `json:"value_id"`
	Resources []int  `json:"resource_indices,omitempty"`
}
type FXAnnotation struct {
	Offset       int     `json:"offset"`
	Name         string  `json:"name"`
	TypeID       int     `json:"type_id"`
	ValueID      int     `json:"value_id"`
	String       *string `json:"literal_string,omitempty"`
	StringStatus string  `json:"string_status,omitempty"`
}
type FXParameter struct {
	Offset      int            `json:"offset"`
	Name        string         `json:"name"`
	TypeID      int            `json:"type_id"`
	ValueID     int            `json:"value_id"`
	Flags       uint32         `json:"flags"`
	Annotations []FXAnnotation `json:"annotations,omitempty"`
}
type FXPass struct {
	Offset      int            `json:"offset"`
	Name        string         `json:"name"`
	Annotations []FXAnnotation `json:"annotations,omitempty"`
	States      []FXState      `json:"states"`
}
type FXTechnique struct {
	Offset      int            `json:"offset"`
	Name        string         `json:"name"`
	Annotations []FXAnnotation `json:"annotations,omitempty"`
	Passes      []FXPass       `json:"passes"`
}
type FXPayload struct {
	preshader     *PresProgram
	preshaderErr  error
	Shader        *D3D9Program `json:"shader,omitempty"`
	Offset        int          `json:"offset"`
	Size          uint32       `json:"size"`
	SHA256        string       `json:"sha256"`
	Kind          string       `json:"kind"`
	FirstWord     string       `json:"first_word,omitempty"`
	ShaderProfile string       `json:"shader_profile,omitempty"`
}
type FXObject struct {
	Offset   int       `json:"offset"`
	ObjectID uint32    `json:"object_id"`
	Payload  FXPayload `json:"payload"`
}
type FXResource struct {
	Offset              int        `json:"offset"`
	TechniqueIndex      uint32     `json:"technique_index"`
	Index               uint32     `json:"index"`
	ElementIndex        uint32     `json:"element_index"`
	StateIndex          uint32     `json:"state_index"`
	Usage               uint32     `json:"usage"`
	ObjectID            uint32     `json:"object_id"`
	TypeID              int        `json:"type_id"`
	ValueID             int        `json:"value_id"`
	Payload             FXPayload  `json:"payload"`
	ReferenceName       string     `json:"reference_name,omitempty"`
	ReferenceParameters []int      `json:"reference_parameter_indices,omitempty"`
	ReferenceStatus     string     `json:"reference_status,omitempty"`
	SelectorUnknown     *uint32    `json:"selector_unknown_word,omitempty"`
	SelectorExpression  *FXPayload `json:"selector_expression,omitempty"`
}

func CompiledAnnotationString(a []FXAnnotation, name string) string {
	var value string
	n := 0
	for _, x := range a {
		if x.Name == name {
			n++
			if x.String != nil {
				value = *x.String
			}
		}
	}
	if n != 1 {
		return ""
	}
	return value
}

var fxTypeNames = [...]string{"void", "bool", "int", "float", "string", "texture", "texture1D", "texture2D", "texture3D", "textureCube", "sampler", "sampler1D", "sampler2D", "sampler3D", "samplerCube", "pixelShader", "vertexShader"}
var fxClassNames = [...]string{"scalar", "vector", "matrixRows", "matrixColumns", "object"}

type fxValueKey struct{ typ, offset int }
type fxReader struct {
	b          []byte
	err        error
	e          CompiledEffect
	types      map[int]int
	values     map[fxValueKey]int
	active     map[fxValueKey]bool
	names      map[int]string
	parameters map[string][]int
	budget     uint64
}

func (d *fxReader) fail(format string, args ...any) {
	if d.err == nil {
		d.err = fmt.Errorf("FXO: "+format, args...)
	}
}
func (d *fxReader) spend(n uint64) bool {
	if d.err != nil {
		return false
	}
	if n > d.budget {
		d.fail("structural work budget exceeded")
		return false
	}
	d.budget -= n
	return true
}
func (d *fxReader) span(off int, n uint64) []byte {
	if d.err != nil {
		return nil
	}
	if off < 8 || off > len(d.b) || n > uint64(len(d.b)-off) {
		d.fail("range at file offset %d, size %d exceeds %d bytes", off, n, len(d.b))
		return nil
	}
	if !d.spend(n) {
		return nil
	}
	return d.b[off : off+int(n)]
}
func (d *fxReader) word(p *int) uint32 {
	b := d.span(*p, 4)
	if b == nil {
		return 0
	}
	*p += 4
	return binary.LittleEndian.Uint32(b)
}
func (d *fxReader) offset(v uint32) int {
	u := uint64(v) + 8
	if u > uint64(len(d.b)) {
		d.fail("body-relative offset %d is outside file", v)
		return 8
	}
	return int(u)
}
func (d *fxReader) count(n uint32, p, minimum int) int {
	if d.err != nil {
		return 0
	}
	if p < 8 || p > len(d.b) || uint64(n)*uint64(minimum) > uint64(len(d.b)-p) {
		d.fail("count %d at file offset %d requires at least %d bytes each", n, p, minimum)
		return 0
	}
	return int(n)
}
func (d *fxReader) cstring(b []byte, context string) string {
	if d.err != nil {
		return ""
	}
	i := bytes.IndexByte(b, 0)
	if i < 0 {
		d.fail("unterminated %s", context)
		return ""
	}
	for _, x := range b[i+1:] {
		if x != 0 {
			d.fail("nonzero bytes after %s terminator", context)
			return ""
		}
	}
	if !utf8.Valid(b[:i]) {
		d.fail("unsupported non-UTF8 %s", context)
		return ""
	}
	return string(b[:i])
}
func (d *fxReader) name(off int) string {
	if s, ok := d.names[off]; ok {
		return s
	}
	p := off
	n := d.word(&p)
	b := d.span(p, uint64(n))
	var s string
	if n != 0 {
		s = d.cstring(b, "name")
	}
	if d.err == nil {
		d.names[off] = s
	}
	return s
}

func (d *fxReader) typ(off int) int {
	if i, ok := d.types[off]; ok {
		return i
	}
	p := off
	t := FXType{Offset: off}
	t.Type, t.Class = d.word(&p), d.word(&p)
	no, se := d.word(&p), d.word(&p)
	t.Elements = d.word(&p)
	if d.err != nil {
		return 0
	}
	if t.Class >= uint32(len(fxClassNames)) {
		d.fail("unsupported class %d at %d (including struct)", t.Class, off)
		return 0
	}
	if t.Type == 0 || t.Type >= uint32(len(fxTypeNames)) {
		d.fail("unsupported type %d at %d", t.Type, off)
		return 0
	}
	t.TypeName, t.ClassName = fxTypeNames[t.Type], fxClassNames[t.Class]
	if t.Class == 4 {
		if t.Type < 4 {
			d.fail("numeric type %d with object class at %d", t.Type, off)
			return 0
		}
	} else {
		if t.Type < 1 || t.Type > 3 {
			d.fail("object type %d with numeric class at %d", t.Type, off)
			return 0
		}
		a, b := d.word(&p), d.word(&p)
		t.Rows, t.Columns = a, b
		if t.Class == 1 {
			t.Rows, t.Columns = b, a
		}
		if t.Rows == 0 || t.Columns == 0 {
			d.fail("zero numeric dimensions at %d", off)
			return 0
		}
	}
	t.Name, t.Semantic = d.name(d.offset(no)), d.name(d.offset(se))
	i := len(d.e.Types)
	if d.err == nil {
		d.types[off] = i
		d.e.Types = append(d.e.Types, t)
	}
	return i
}

func (d *fxReader) value(tid, off, depth int) int {
	if d.err != nil {
		return 0
	}
	k := fxValueKey{tid, off}
	if d.active[k] {
		d.fail("cyclic sampler/value reference at %d", off)
		return 0
	}
	if id, ok := d.values[k]; ok {
		return id
	}

	if depth > 128 {
		d.fail("sampler/value nesting exceeds parser safety depth 128")
		return 0
	}
	t := d.e.Types[tid]
	n := uint64(t.Elements)
	if n == 0 {
		n = 1
	}
	p := off
	v := FXValue{Offset: off, TypeID: tid}
	id := len(d.e.Values)
	d.values[k] = id
	d.e.Values = append(d.e.Values, v)
	d.active[k] = true
	defer delete(d.active, k)
	if t.Class != 4 {

		limit := uint64(len(d.b)) / 4
		if n > limit/uint64(t.Rows) {
			d.fail("numeric default dimensions exceed file at %d", off)
			return 0
		}
		n *= uint64(t.Rows)
		if n > limit/uint64(t.Columns) {
			d.fail("numeric default dimensions exceed file at %d", off)
			return 0
		}
		n *= uint64(t.Columns)
		b := d.span(off, n*4)
		if d.err == nil {
			v.Words = make([]uint32, int(n))
			for i := range v.Words {
				v.Words[i] = binary.LittleEndian.Uint32(b[i*4:])
			}
		}
	} else if t.Type >= 10 && t.Type <= 14 {
		if n > uint64(len(d.b))/4 {
			d.fail("sampler array count exceeds file at %d", off)
			return 0
		}
		for i := uint64(0); i < n && d.err == nil; i++ {
			s := FXSampler{Offset: p}
			count := d.word(&p)
			for j, count := 0, d.count(count, p, 16); j < count && d.err == nil; j++ {
				s.States = append(s.States, d.state(&p, depth+1))
			}
			v.Samplers = append(v.Samplers, s)
		}
	} else {
		b := d.span(off, n*4)
		if d.err == nil {
			v.ObjectIDs = make([]uint32, int(n))
			for i := range v.ObjectIDs {
				x := binary.LittleEndian.Uint32(b[i*4:])
				if x >= d.e.ObjectCount {
					d.fail("object id %d exceeds object count %d", x, d.e.ObjectCount)
					break
				}
				v.ObjectIDs[i] = x
			}
		}
	}
	d.e.Values[id] = v
	return id
}

func (d *fxReader) state(p *int, depth int) FXState {
	s := FXState{Offset: *p}
	s.Operation, s.Index = d.word(p), d.word(p)
	to, vo := d.word(p), d.word(p)
	if d.err != nil {
		return s
	}
	if s.Operation >= uint32(len(fxStateOperations)) {
		d.fail("unsupported state operation %d at %d", s.Operation, s.Offset)
		return s
	}
	s.Category, s.Name = fxStateOperations[s.Operation][0], fxStateOperations[s.Operation][1]
	s.TypeID = d.typ(d.offset(to))
	s.ValueID = d.value(s.TypeID, d.offset(vo), depth)
	return s
}
