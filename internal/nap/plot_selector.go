// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"bonasusx5/internal/assets"
)

type PlotModelFiles map[string]*plotSourceFile
type plotSourceFile struct {
	data     []byte
	geometry *Geometry
	source   AssetRef
	names    map[string]int
}

func avASCIIName(name string) string {
	for i := 0; i < len(name); i++ {
		if name[i] < 'A' || name[i] > 'Z' {
			continue
		}
		b := []byte(name)
		for j := i; j < len(b); j++ {
			if b[j] >= 'A' && b[j] <= 'Z' {
				b[j] += 'a' - 'A'
			}
		}
		return string(b)
	}
	return name
}

func walkAV(records []NIFRecordRange, root int, visit func(int)) error {
	return walkLinkedAV(records, nil, root, visit)
}

func walkLinkedAV(records []NIFRecordRange, graph []sceneObject, root int, visit func(int)) error {
	stack := []int{root}
	seen := make(map[int]bool)
	for len(stack) > 0 {
		last := len(stack) - 1
		i := stack[last]
		stack = stack[:last]
		if i < 0 || i >= len(records) || records[i].Local == nil {
			return errors.New("invalid AV object")
		}
		if seen[i] {
			continue
		}
		seen[i] = true
		visit(i)
		refs := records[i].References
		for j := len(refs) - 1; j >= 0; j-- {
			ref := refs[j]
			if ref.Value >= 0 && strings.HasPrefix(ref.Role, "child[") {
				if graph != nil {
					if int(ref.Value) >= len(graph) {
						return errors.New("invalid linked AV child")
					}
					if !linkedChild(graph, i, j, int(ref.Value)) {
						continue
					}
				}
				stack = append(stack, int(ref.Value))
			}
		}
	}
	return nil
}

func (files PlotModelFiles) load(c *assets.Catalog, path string) (*plotSourceFile, error) {
	if file := files[path]; file != nil {
		return file, nil
	}
	data, ref, err := sourceBytes(c, path)
	if err != nil {
		return nil, err
	}
	g, err := decodeGeometry(data, true)
	if err != nil {
		return nil, err
	}
	if len(g.Walk.Roots) != 1 {
		return nil, fmt.Errorf("named plot requires a single NIF root in %s", path)
	}
	file := &plotSourceFile{data: data, source: ref, geometry: g, names: make(map[string]int)}
	err = walkAV(g.Walk.Records, int(g.Walk.Roots[0].Value), func(i int) {
		key := avASCIIName(g.Walk.Records[i].Name)
		if _, exists := file.names[key]; !exists {
			file.names[key] = i
		}
	})
	if err != nil {
		return nil, err
	}
	if files != nil {
		files[path] = file
	}
	return file, nil
}

var plotDecimal = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?`)

func namedPlotTranslation(text *string) ([3]float32, error) {
	var out [3]float32
	if text == nil {
		return out, nil
	}
	rest := *text
	for axis := range out {
		token := strings.TrimLeft(rest, " \t\n\r\v\f")
		if token == "" {
			return out, errors.New("incomplete plot pretranslation")
		}
		number := plotDecimal.FindString(token)
		if number == "" {
			word := avASCIIName(strings.TrimLeft(token, "+-"))
			if strings.HasPrefix(word, "nan") || strings.HasPrefix(word, "inf") {
				return out, errors.New("nonfinite plot pretranslation")
			}
			break
		}
		if len(number) < len(token) && strings.ContainsRune("xXeE", rune(token[len(number)])) {
			return out, errors.New("invalid decimal plot pretranslation")
		}
		v, err := strconv.ParseFloat(number, 32)
		if err != nil {
			return out, err
		}
		out[axis] = float32(v)
		if axis < 2 {
			var ok bool
			_, rest, ok = strings.Cut(rest, ",")
			if !ok {
				return out, errors.New("missing comma in plot pretranslation")
			}
		}
	}
	return out, nil
}

func (f *plotSourceFile) selectRoot(name string, text *string) (*Rig, error) {
	root, ok := f.names[avASCIIName(name)]
	if !ok {
		return nil, fmt.Errorf("%w: plot selector %q", fs.ErrNotExist, name)
	}
	pre, err := namedPlotTranslation(text)
	if err != nil {
		return nil, err
	}
	model := *f.geometry
	records := slices.Clone(model.Walk.Records)
	keep := make([]bool, len(records))
	if err := walkAV(records, root, func(i int) { keep[i] = true }); err != nil {
		return nil, err
	}
	for i, r := range records {
		if r.Local != nil && !keep[i] {
			records[i].Local = nil
			records[i].References = nil
		}
	}
	model.Shapes = nil
	for _, sh := range f.geometry.Shapes {
		if keep[sh.Object] {
			model.Shapes = append(model.Shapes, sh)
		}
	}
	local := *records[root].Local
	local.Translation = NIFVec3{pre[0], pre[1], pre[2]}
	records[root].Local = &local
	if typ := records[root].Type; typ == "NiTriShape" || typ == "NiTriStrips" {
		wrapper := NIFRecordRange{Index: uint32(len(records)), Type: "NiNode", Local: &NIFTransformRaw{Scale: 1, Rotation: NIFMatrix3Raw{1, 0, 0, 0, 1, 0, 0, 0, 1}}, References: []NIFRawReference{{Role: "child[0]", Value: int32(root)}}}
		root = len(records)
		records = append(records, wrapper)
	} else if !strings.HasSuffix(typ, "Node") {
		return nil, fmt.Errorf("unsupported named plot object %s", typ)
	}
	model.Walk.Records = records
	model.Walk.Roots = []NIFRawReference{{Role: "root[0]", Value: int32(root)}}
	return model.prepareRig(f.data)
}

func (files PlotModelFiles) LoadPlaced(c *assets.Catalog, nif, kfm string, sequence uint16, pre *string) (*PlotModel, error) {
	path, name, named := strings.Cut(nif, "::")
	if !named {
		return LoadPlacedPlotModel(c, nif, kfm, sequence)
	}
	file, err := files.load(c, path)
	if err != nil {
		return nil, err
	}
	rig, err := file.selectRoot(name, pre)
	if err != nil {
		return nil, err
	}
	rig.sourcePath = path
	m := &PlotModel{Body: rig, BodyRef: file.source, BodyPath: path}
	return m.bindPlotAction(c, kfm, sequence)
}
