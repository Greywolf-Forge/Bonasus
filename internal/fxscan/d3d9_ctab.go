// SPDX-License-Identifier: MIT
package fxscan

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"unicode/utf8"
)

type D3D9ConstantTable struct {
	Offset    int                `json:"byte_offset"`
	Size      uint32             `json:"header_bytes"`
	Creator   string             `json:"creator"`
	Version   uint32             `json:"version"`
	Flags     uint32             `json:"flags"`
	Target    string             `json:"target"`
	Constants []D3D9Constant     `json:"constants"`
	Types     []D3D9ConstantType `json:"types"`
	Status    string             `json:"status"`
}

type D3D9Constant struct {
	Offset           int      `json:"ctab_offset"`
	Name             string   `json:"name"`
	RegisterSet      uint16   `json:"register_set"`
	RegisterSetName  string   `json:"register_set_name"`
	RegisterIndex    uint16   `json:"register_index"`
	RegisterCount    uint16   `json:"register_count"`
	Reserved         uint16   `json:"reserved"`
	TypeID           int      `json:"type_id"`
	DefaultOffset    uint32   `json:"default_offset,omitempty"`
	DefaultWords     []uint32 `json:"default_words,omitempty"`
	DefaultStatus    string   `json:"default_status"`
	EffectParameters []int    `json:"effect_parameter_indices,omitempty"`
	EffectReference  string   `json:"effect_reference_status"`
}

type D3D9ConstantType struct {
	Offset    int                `json:"ctab_offset"`
	Class     uint16             `json:"class"`
	ClassName string             `json:"class_name"`
	Type      uint16             `json:"type"`
	TypeName  string             `json:"type_name"`
	Rows      uint16             `json:"rows"`
	Columns   uint16             `json:"columns"`
	Elements  uint16             `json:"elements"`
	Members   []D3D9StructMember `json:"members,omitempty"`
}

type D3D9StructMember struct {
	Offset int    `json:"ctab_offset"`
	Name   string `json:"name"`
	TypeID int    `json:"type_id"`
}

type ctabReader struct {
	b      []byte
	table  D3D9ConstantTable
	types  map[uint32]int
	active map[uint32]bool
	names  map[uint32]string
	budget uint64
}

func (d *ctabReader) span(off uint32, n uint64) ([]byte, error) {
	if uint64(off) > uint64(len(d.b)) || n > uint64(len(d.b))-uint64(off) {
		return nil, fmt.Errorf("range at %d, size %d exceeds %d CTAB bytes", off, n, len(d.b))
	}
	if n > d.budget {
		return nil, fmt.Errorf("CTAB work budget exceeded")
	}
	d.budget -= n
	return d.b[int(off):int(uint64(off)+n)], nil
}
func (d *ctabReader) name(off uint32) (string, error) {
	if off == 0 {
		return "", nil
	}
	if s, ok := d.names[off]; ok {
		return s, nil
	}
	if uint64(off) >= uint64(len(d.b)) {
		return "", fmt.Errorf("string offset %d out of range", off)
	}
	b := d.b[int(off):]
	n := bytes.IndexByte(b, 0)
	if n < 0 {
		return "", fmt.Errorf("unterminated string at %d", off)
	}
	if _, err := d.span(off, uint64(n+1)); err != nil {
		return "", err
	}
	if !utf8.Valid(b[:n]) {
		return "", fmt.Errorf("unsupported non-UTF8 string at %d", off)
	}
	s := string(b[:n])
	d.names[off] = s
	return s, nil
}

func decodeD3D9CTAB(b []byte) (*D3D9ConstantTable, error) {
	d := ctabReader{b: b, types: map[uint32]int{}, active: map[uint32]bool{}, names: map[uint32]string{}, budget: uint64(len(b)) * 32}
	h, err := d.span(0, 28)
	if err != nil {
		return nil, err
	}
	u32 := binary.LittleEndian.Uint32
	u16 := binary.LittleEndian.Uint16
	d.table = D3D9ConstantTable{Size: u32(h), Version: u32(h[8:]), Flags: u32(h[20:]), Status: "decoded-constant-table; register declarations are not runtime values"}
	if d.table.Size != 28 {
		return nil, fmt.Errorf("unsupported CTAB header size %d", d.table.Size)
	}
	if d.table.Creator, err = d.name(u32(h[4:])); err != nil {
		return nil, err
	}
	if d.table.Target, err = d.name(u32(h[24:])); err != nil {
		return nil, err
	}
	count, info := u32(h[12:]), u32(h[16:])
	rows, err := d.span(info, uint64(count)*20)
	if err != nil {
		return nil, err
	}
	for i := uint32(0); i < count; i++ {
		r := rows[int(i)*20:]
		c := D3D9Constant{Offset: int(info) + int(i)*20, RegisterSet: u16(r[4:]), RegisterIndex: u16(r[6:]), RegisterCount: u16(r[8:]), Reserved: u16(r[10:]), DefaultOffset: u32(r[16:]), DefaultStatus: "not-present", EffectReference: "no-effect-context"}
		if c.Name, err = d.name(u32(r)); err != nil {
			return nil, err
		}
		if c.TypeID, err = d.typ(u32(r[12:]), 0); err != nil {
			return nil, err
		}
		sets := []string{"bool", "int4", "float4", "sampler"}
		if int(c.RegisterSet) < len(sets) {
			c.RegisterSetName = sets[c.RegisterSet]
		} else {
			c.RegisterSetName = "unknown-register-set"
		}
		if c.DefaultOffset != 0 {
			n := uint64(c.RegisterCount)
			switch c.RegisterSet {
			case 0:
			case 1, 2:
				n *= 4
			default:
				if _, err = d.span(c.DefaultOffset, 0); err != nil {
					return nil, err
				}
				c.DefaultStatus = "opaque-default-for-nonnumeric-register-set"
				n = 0
			}
			if c.RegisterSet <= 2 {
				data, e := d.span(c.DefaultOffset, n*4)
				if e != nil {
					return nil, e
				}
				c.DefaultWords = d3d9Words(data)
				c.DefaultStatus = "decoded-register-words"
			}
		}
		d.table.Constants = append(d.table.Constants, c)
	}
	return &d.table, nil
}

func (d *ctabReader) typ(off uint32, depth int) (int, error) {
	if d.active[off] {
		return 0, fmt.Errorf("cyclic CTAB type at %d", off)
	}
	if id, ok := d.types[off]; ok {
		return id, nil
	}
	if depth > 128 {
		return 0, fmt.Errorf("CTAB type nesting exceeds safety depth 128")
	}
	b, err := d.span(off, 16)
	if err != nil {
		return 0, err
	}
	u16 := binary.LittleEndian.Uint16
	u32 := binary.LittleEndian.Uint32
	t := D3D9ConstantType{Offset: int(off), Class: u16(b), Type: u16(b[2:]), Rows: u16(b[4:]), Columns: u16(b[6:]), Elements: u16(b[8:])}
	classes := []string{"scalar", "vector", "matrixRows", "matrixColumns", "object", "struct"}
	types := []string{"void", "bool", "int", "float", "string", "texture", "texture1D", "texture2D", "texture3D", "textureCube", "sampler", "sampler1D", "sampler2D", "sampler3D", "samplerCube", "pixelShader", "vertexShader", "pixelFragment", "vertexFragment", "unsupported"}
	if int(t.Class) < len(classes) {
		t.ClassName = classes[t.Class]
	} else {
		t.ClassName = "unknown-class"
	}
	if int(t.Type) < len(types) {
		t.TypeName = types[t.Type]
	} else {
		t.TypeName = "unknown-type"
	}
	count, info := u16(b[10:]), u32(b[12:])
	members, err := d.span(info, uint64(count)*8)
	if err != nil {
		return 0, err
	}
	id := len(d.table.Types)
	d.types[off] = id
	d.active[off] = true
	d.table.Types = append(d.table.Types, t)
	defer delete(d.active, off)
	for i := uint16(0); i < count; i++ {
		m := members[int(i)*8:]
		member := D3D9StructMember{Offset: int(info) + int(i)*8}
		if member.Name, err = d.name(u32(m)); err != nil {
			return 0, err
		}
		if member.TypeID, err = d.typ(u32(m[4:]), depth+1); err != nil {
			return 0, err
		}
		t.Members = append(t.Members, member)
	}
	d.table.Types[id] = t
	return id, nil
}
