// SPDX-License-Identifier: MIT
package napcheck

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strings"

	"bonasusx5/internal/xmlhost"
)

type Art struct {
	Kind, Type, NIF, ShaderNIF, KFM, Path string
	BackgroundKFM                         string        `json:",omitempty"`
	WhiteFlag                             string        `json:",omitempty"`
	AttachmentScale                       string        `json:",omitempty"`
	Effect                                *EffectFields `json:",omitempty"`
}

type EffectFields struct {
	Scale, UpdateRate, IsProjectile string
}

type XMLReader string

const (
	FXML     XMLReader = "fxml"
	RapidXML XMLReader = "rapidxml"
)

func (r XMLReader) Validate() error {
	switch r {
	case "", FXML, RapidXML:
		return nil
	}
	return fmt.Errorf("unknown SDK XML reader %q", r)
}

func rapidMarkup(raw []byte) ([]byte, error) {
	var out []byte
	for pos := 0; pos < len(raw); {
		i := bytes.IndexByte(raw[pos:], '<')
		if i < 0 {
			break
		}
		pos += i
		var start, end string
		switch {
		case bytes.HasPrefix(raw[pos:], []byte("<!--")):
			start, end = "<!--", "-->"
		case bytes.HasPrefix(raw[pos:], []byte("<![CDATA[")):
			start, end = "<![CDATA[", "]]>"
		case bytes.HasPrefix(raw[pos:], []byte("<?")):
			start, end = "<?", "?>"
		case bytes.HasPrefix(raw[pos:], []byte("<!")):
			return nil, fmt.Errorf("unsupported XML declaration at byte %d", pos)
		default:
			pos++
			continue
		}
		begin := pos + len(start)
		n := bytes.Index(raw[begin:], []byte(end))
		if n < 0 {
			return nil, fmt.Errorf("unterminated %s at byte %d", start, pos)
		}
		if start == "<!--" {
			if out == nil {
				out = bytes.Clone(raw)
			}
			for j := begin; j < begin+n; j++ {
				if out[j] != '\r' && out[j] != '\n' {
					out[j] = ' '
				}
			}
		}
		pos = begin + n + len(end)
	}
	if out != nil {
		return out, nil
	}
	return raw, nil
}

type MeshGroup struct {
	Required, Early, Middle, Late string
}

type StyleUnit struct {
	UnitType string
	Groups   []MeshGroup
}

type Definition struct {
	Art
	NoShaderNIF, ShadowNIF string      `json:",omitempty"`
	Models                 []string    `json:",omitempty"`
	Groups                 []MeshGroup `json:",omitempty"`
	StyleUnits             []StyleUnit `json:",omitempty"`
}

type Document struct {
	Definitions []Definition
	Diagnostics []string `json:",omitempty"`
}

func (r XMLReader) Art(data []byte) ([]Art, error) {
	doc, err := r.Declarations(data)
	if err != nil {
		return nil, err
	}
	return doc.Art(), nil
}

func (doc Document) Art() []Art {
	var rows []Art
	for _, row := range doc.Definitions {
		if isArtDeclaration(row.Kind) {
			rows = append(rows, row.Art)
		}
	}
	return rows
}

func isArtDeclaration(tag string) bool {
	return strings.HasSuffix(tag, "ArtInfo") || tag == "EffectInfo" || tag == "AttachableInfo"
}

func (r XMLReader) Declarations(data []byte) (Document, error) {
	if err := r.Validate(); err != nil {
		return Document{}, err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return Document{}, errors.New("NUL in XML source")
	}
	if r == RapidXML {
		var err error
		data, err = rapidMarkup(data)
		if err != nil {
			return Document{}, err
		}
	}
	decoder, err := xmlhost.InputDecoder(data, xmlhost.CommonACP)
	if err != nil {
		return Document{}, err
	}
	next := decoder.Token
	if r == RapidXML {

		next = decoder.RawToken
	}
	var doc Document
	var stack []xml.Name
	var row *Definition
	var field *string
	var text strings.Builder
	var seen map[string]bool
	root, level, target := false, 0, 0
	for {
		token, e := next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return Document{}, e
		}
		depth := len(stack)
		switch t := token.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name)
			depth++
			if depth == 1 {
				if root {
					return Document{}, errors.New("multiple XML roots")
				}
				root = true
			}
			tag := t.Name.Local
			if row == nil {
				if isArtDeclaration(tag) || tag == "UnitInfo" || tag == "UnitArtStyleTypeInfo" {
					doc.Definitions = append(doc.Definitions, Definition{Art: Art{Kind: tag}})
					row, level = &doc.Definitions[len(doc.Definitions)-1], depth
					seen = make(map[string]bool)
				}
			} else if field == nil {
				field = row.start(stack[level:], seen)
				if field != nil {
					target = depth
				}
			}
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) != 0 {
				return Document{}, errors.New("text outside XML root")
			}
			if field != nil && (r != RapidXML || depth == target && text.Len() == 0) {
				text.Write(t)
			}
		case xml.EndElement:
			if depth == 0 {
				return Document{}, errors.New("unexpected closing tag")
			}
			if r == RapidXML && t.Name != stack[depth-1] {
				line, col := decoder.InputPos()
				doc.Diagnostics = append(doc.Diagnostics, fmt.Sprintf("RapidXML at %d:%d closes <%s> with </%s>", line, col, stack[depth-1].Local, t.Name.Local))
			}
			if field != nil && depth == target {
				value := text.String()
				if r != RapidXML {
					value = strings.Trim(value, " \t\r\n")
				}
				*field = value
				text.Reset()
				field = nil
			}
			if depth == level {
				row = nil
			}
			stack = stack[:depth-1]
		case xml.Directive:
			return Document{}, errors.New("unsupported XML directive")
		}
	}
	if !root || len(stack) != 0 {
		return Document{}, errors.New("incomplete XML document")
	}
	return doc, nil
}

func (d *Definition) start(path []xml.Name, seen map[string]bool) *string {
	tag := path[len(path)-1].Local
	if len(path) == 1 {
		if seen[tag] {
			return nil
		}
		seen[tag] = true
		if d.Kind == "AttachableInfo" && tag == "fScale" {
			return &d.AttachmentScale
		}
		if d.Kind == "EffectInfo" {
			if d.Effect == nil {
				d.Effect = new(EffectFields)
			}
			switch tag {
			case "fScale":
				return &d.Effect.Scale
			case "fUpdateRate":
				return &d.Effect.UpdateRate
			case "bIsProjectile":
				return &d.Effect.IsProjectile
			}
		}
		switch tag {
		case "bWhiteFlag":
			return &d.WhiteFlag
		case "Path":
			return &d.Path
		case "Type":
			return &d.Type
		case "NIF":
			return &d.NIF
		case "SHADERNIF":
			return &d.ShaderNIF
		case "KFM":
			return &d.KFM
		case "BackgroundKFM":
			return &d.BackgroundKFM
		case "NoShaderNIF":
			return &d.NoShaderNIF
		}
		return nil
	}
	if tag == "ShadowNIF" && len(path) == 2 && path[0].Local == "ShadowDef" && !seen[tag] {
		seen[tag] = true
		return &d.ShadowNIF
	}
	if tag == "ModelFile" && d.Kind == "FeatureArtInfo" {
		d.Models = append(d.Models, "")
		return &d.Models[len(d.Models)-1]
	}
	if d.Kind == "UnitInfo" && path[0].Local == "UnitMeshGroups" {
		return meshField(&d.Groups, path[1:], seen)
	}
	if d.Kind != "UnitArtStyleTypeInfo" || path[0].Local != "StyleUnits" || path[1].Local != "StyleUnit" {
		return nil
	}
	if len(path) == 2 {
		d.StyleUnits = append(d.StyleUnits, StyleUnit{})
		delete(seen, "UnitType")
		return nil
	}
	u := &d.StyleUnits[len(d.StyleUnits)-1]
	if len(path) == 3 && tag == "UnitType" && !seen[tag] {
		seen[tag] = true
		return &u.UnitType
	}
	return meshField(&u.Groups, path[2:], seen)
}

func meshField(groups *[]MeshGroup, path []xml.Name, seen map[string]bool) *string {
	if path[0].Local != "UnitMeshGroup" {
		return nil
	}
	if len(path) == 1 {
		*groups = append(*groups, MeshGroup{})
		for _, k := range []string{"iRequired", "EarlyArtDefineTag", "MiddleArtDefineTag", "LateArtDefineTag"} {
			delete(seen, k)
		}
		return nil
	}
	if len(path) != 2 {
		return nil
	}
	tag := path[1].Local
	if seen[tag] {
		return nil
	}
	seen[tag] = true
	g := &(*groups)[len(*groups)-1]
	switch tag {
	case "iRequired":
		return &g.Required
	case "EarlyArtDefineTag":
		return &g.Early
	case "MiddleArtDefineTag":
		return &g.Middle
	case "LateArtDefineTag":
		return &g.Late
	}
	return nil
}

func UnitArt(rows []Art, name string) (selected Art, index int, err error) {
	return artRecord(rows, name, func(kind string) bool { return kind == "UnitArtInfo" })
}

func EffectArt(rows []Art, name string) (Art, int, error) {
	return artRecord(rows, name, func(kind string) bool { return kind == "EffectInfo" })
}

func AttachableArt(rows []Art, name string) (Art, int, error) {
	return artRecord(rows, name, func(kind string) bool { return kind == "AttachableInfo" })
}

func PlotArt(rows []Art, name string) (Art, int, error) {
	return artRecord(rows, name, func(kind string) bool { return kind == "BonusArtInfo" || kind == "ImprovementArtInfo" })
}

func MiscArt(rows []Art, name string) (Art, int, error) {
	return artRecord(rows, name, func(kind string) bool { return kind == "MiscArtInfo" })
}

func LeaderArt(rows []Art, name string) (Art, int, error) {
	return artRecord(rows, name, func(kind string) bool { return kind == "LeaderheadArtInfo" })
}

func artRecord(rows []Art, name string, accept func(string) bool) (selected Art, index int, err error) {
	count, index, n := 0, -1, 0
	for _, row := range rows {
		if !accept(row.Kind) {
			continue
		}
		if row.Type == name {
			selected, index, count = row, n, count+1
		}
		n++
	}
	if count != 1 {
		return selected, index, fmt.Errorf("explicit ArtInfo %q requires exactly one declaration; found %d", name, count)
	}
	return selected, index, nil
}
