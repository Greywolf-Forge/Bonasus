// SPDX-License-Identifier: MIT
package napcheck

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/xmlhost"
)

type EffectSettings struct {
	Scale, UpdateRate float32
	Projectile        bool
}

func (f *EffectFields) Settings() (EffectSettings, error) {
	if f == nil {
		return EffectSettings{}, errors.New("EffectInfo has no playback fields")
	}
	var v EffectSettings
	for _, field := range []struct {
		tag, raw string
		dst      *float32
	}{{"fScale", f.Scale, &v.Scale}, {"fUpdateRate", f.UpdateRate, &v.UpdateRate}} {
		n, err := strconv.ParseFloat(strings.TrimSpace(field.raw), 64)
		if err != nil || math.IsNaN(n) || math.IsInf(float64(float32(n)), 0) {
			return v, fmt.Errorf("EffectInfo invalid %s %q", field.tag, field.raw)
		}
		*field.dst = float32(n)
	}
	p, err := strconv.ParseInt(strings.TrimSpace(f.IsProjectile), 10, 32)
	if err != nil {
		return v, fmt.Errorf("EffectInfo bIsProjectile: %w", err)
	}
	v.Projectile = p != 0
	return v, nil
}

type AnimationCatalog struct {
	reader                 XMLReader
	categories, paths      []xmlhost.Cursor
	categoryIDs, operators map[string]int32
	entries                map[int32][]presentation.UnitPathEntry
}

func (a *AnimationCatalog) text(c xmlhost.Cursor) string {
	if a.reader == RapidXML {
		return c.RawText()
	}
	return c.Text()
}

func LoadAnimations(catalog *assets.Catalog, reader XMLReader) (*AnimationCatalog, error) {
	if err := reader.Validate(); err != nil {
		return nil, err
	}
	a := &AnimationCatalog{reader: reader, operators: make(map[string]int32), entries: make(map[int32][]presentation.UnitPathEntry)}
	load := func(file, list, tag string) (xmlhost.Cursor, error) {
		var c xmlhost.Cursor
		if e := c.Load(catalog, file); e != nil {
			return c, e
		}
		if !c.Locate(c.Tag() + "/" + list + "/" + tag) {
			return c, fmt.Errorf("%s missing %s", file, tag)
		}
		return c, nil
	}
	op, err := load("XML/GlobalTypes.xml", "AnimationOperatorTypes", "AnimationOperatorType")
	if err != nil {
		return nil, err
	}
	for id := int32(0); ; id++ {
		name := a.text(op)
		if _, ok := a.operators[name]; ok || name == "" {
			return nil, fmt.Errorf("ambiguous animation operator %q", name)
		}
		a.operators[name] = 1001 + id
		if !op.NextSiblingByTag("AnimationOperatorType") {
			break
		}
	}
	infos := func(file, list, tag string) ([]xmlhost.Cursor, map[string]int32, error) {
		c, e := load(file, list, tag)
		if e != nil {
			return nil, nil, e
		}
		ids := make(map[string]int32)
		var rows []xmlhost.Cursor
		for {
			key := c
			if !key.ChildByTag("Type") || a.text(key) == "" {
				return nil, nil, fmt.Errorf("%s missing Type", tag)
			}
			name := a.text(key)
			if id, ok := ids[name]; ok {
				rows[id] = c
			} else {
				ids[name] = int32(len(rows))
				rows = append(rows, c)
			}
			if !c.NextSiblingByTag(tag) {
				break
			}
		}
		return rows, ids, nil
	}
	a.categories, a.categoryIDs, err = infos("XML/Units/Civ4AnimationInfos.xml", "AnimationCategories", "AnimationCategory")
	if err != nil {
		return nil, err
	}
	a.paths, _, err = infos("XML/Units/Civ4AnimationPathInfos.xml", "AnimationPaths", "AnimationPath")
	if err != nil {
		return nil, err
	}
	return a, nil
}

func animField(rows []xmlhost.Cursor, id int32, field string) (xmlhost.Cursor, error) {
	if id >= 0 && int(id) < len(rows) {
		c := rows[id]
		if c.ChildByTag(field) {
			return c, nil
		}
	}
	return xmlhost.Cursor{}, fmt.Errorf("animation row %d has no %s", id, field)
}

func (a *AnimationCatalog) CategoryBase(id int32) (int32, error) {
	c, e := animField(a.categories, id, "BaseID")
	if e != nil {
		return 0, e
	}
	return c.Int()
}
func (a *AnimationCatalog) CategoryDefault(id int32) (int32, error) {
	c, e := animField(a.categories, id, "DefaultTo")
	if e != nil {
		return 0, e
	}
	next, ok := a.categoryIDs[a.text(c)]
	if !ok {
		return 0, fmt.Errorf("animation category %d has unknown DefaultTo %q", id, a.text(c))
	}
	return next, nil
}
func (a *AnimationCatalog) PathMission(id int32) (bool, error) {
	c, e := animField(a.paths, id, "bMissionPath")
	if e != nil {
		return false, e
	}
	return c.Bool()
}
func (a *AnimationCatalog) PathEntries(id int32) ([]presentation.UnitPathEntry, error) {
	if v, ok := a.entries[id]; ok {
		return v, nil
	}
	c, e := animField(a.paths, id, "PathEntry")
	if e != nil {
		return nil, e
	}
	var v []presentation.UnitPathEntry
	for {
		field := c
		var x presentation.UnitPathEntry
		var ok bool
		if field.ChildByTag("Category") {
			x.Code, ok = a.categoryIDs[a.text(field)]
		} else if field.ChildByTag("Operator") {
			x.Code, ok = a.operators[a.text(field)]
			param := c
			if param.ChildByTag("Parameter") {
				x.Parameter, e = param.Float()
				if e != nil {
					return nil, e
				}
			}
		}
		if !ok {
			return nil, fmt.Errorf("animation path %d entry %d has unknown %s %q", id, len(v), field.Tag(), a.text(field))
		}
		v = append(v, x)
		if !c.NextSiblingByTag("PathEntry") {
			break
		}
	}
	a.entries[id] = v
	return v, nil
}

func (a Art) AttachableScale() (float32, error) {
	if a.Kind != "AttachableInfo" {
		return 0, fmt.Errorf("scale requires AttachableInfo, got %q", a.Kind)
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(a.AttachmentScale), 64)
	if err != nil || math.IsNaN(n) || math.IsInf(float64(float32(n)), 0) {
		return 0, fmt.Errorf("AttachableInfo %q invalid fScale %q", a.Type, a.AttachmentScale)
	}
	return float32(n), nil
}
