package audio

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/xmlhost"
)

type Category int32

const (
	Infer      Category = -1
	TwoD       Category = 3
	ThreeD     Category = 4
	Soundscape Category = 5
)

type schema struct{ file, root, record string }

var schemas = map[Category]schema{
	TwoD:       {"XML/Audio/Audio2DScripts.xml", "Script2DSounds", "Script2DSound"},
	ThreeD:     {"XML/Audio/Audio3DScripts.xml", "Script3DSounds", "Script3DSound"},
	Soundscape: {"XML/Audio/AudioSoundscapeScripts.xml", "ScriptSoundscapes", "ScriptSoundscape"},
}

type Record struct{ ScriptID, SoundID, SoundType string }
type family struct {
	rows   []Record
	first  map[string]int32
	source assets.Source
}
type Catalog struct{ families map[Category]family }

func fold(id string) string {
	for i := 0; i < len(id); i++ {
		if id[i] >= 'a' && id[i] <= 'z' {
			b := []byte(id)
			for j := i; j < len(b); j++ {
				if b[j] >= 'a' && b[j] <= 'z' {
					b[j] -= 'a' - 'A'
				}
			}
			return string(b)
		}
	}
	return id
}

func ScriptCategory(name string) Category {
	if len(name) < 4 {
		return Infer
	}
	switch fold(name[:4]) {
	case "AS2D":
		return TwoD
	case "AS3D":
		return ThreeD
	case "ASSS":
		return Soundscape
	}
	return Infer
}

func (c *Catalog) Load(vfs *assets.Catalog, cp xmlhost.CodePage, categories ...Category) ([]assets.Source, error) {
	staged := make(map[Category]family, len(categories))
	var sources []assets.Source
	for _, cat := range categories {
		s, valid := schemas[cat]
		if !valid {
			return nil, fmt.Errorf("unsupported audio tag category %d", cat)
		}
		if _, loaded := c.families[cat]; loaded {
			return nil, fmt.Errorf("audio category %d already loaded", cat)
		}
		if _, repeated := staged[cat]; repeated {
			return nil, fmt.Errorf("audio category %d requested twice", cat)
		}
		f, err := readFamily(vfs, cp, cat, s)
		if err != nil {
			return nil, fmt.Errorf("audio category %d from %s: %w", cat, s.file, err)
		}
		staged[cat] = f
		sources = append(sources, f.source)
	}
	if c.families == nil {
		c.families = make(map[Category]family)
	}
	for cat, f := range staged {
		c.families[cat] = f
	}
	return sources, nil
}

func readFamily(vfs *assets.Catalog, cp xmlhost.CodePage, cat Category, s schema) (family, error) {
	var c xmlhost.Cursor
	if err := c.LoadWithCodePage(vfs, s.file, cp); err != nil {
		return family{}, err
	}
	if c.Tag() != s.root {
		return family{}, fmt.Errorf("expected %s root, got %s", s.root, c.Tag())
	}
	f := family{source: c.Source, first: make(map[string]int32)}
	if !c.Child() {
		return f, nil
	}
	for {
		if !c.IsComment() {
			if c.Tag() != s.record {
				return family{}, fmt.Errorf("unexpected %s inside %s", c.Tag(), s.root)
			}
			if err := f.add(c, cat); err != nil {
				return family{}, err
			}
		}
		if !c.Next() {
			break
		}
	}
	return f, nil
}

func (f *family) add(c xmlhost.Cursor, cat Category) error {
	row, err := readRecord(c, cat)
	if err != nil {
		return fmt.Errorf("record %d: %w", len(f.rows), err)
	}
	if len(f.rows) > math.MaxInt32 {
		return errors.New("audio ordinal exceeds SDK int")
	}
	key := fold(row.ScriptID)
	if _, found := f.first[key]; !found {
		f.first[key] = int32(len(f.rows))
	}
	f.rows = append(f.rows, row)
	return nil
}

func fieldNode(c xmlhost.Cursor, tag string) (xmlhost.Cursor, error) {
	if c.ChildrenByTag(tag) != 1 || !c.ChildByTag(tag) {
		return c, fmt.Errorf("required one %s", tag)
	}
	if c.Text() == "" || c.NumChildren() != 0 {
		return c, fmt.Errorf("empty or nested %s", tag)
	}
	return c, nil
}

func field(c xmlhost.Cursor, tag string) (string, error) {
	c, err := fieldNode(c, tag)
	if err != nil {
		return "", err
	}
	if _, err := c.NarrowText(); err != nil {
		return "", err
	}
	return c.Text(), nil
}

type sourceOrdinals map[uint32]int

func readSourceOrdinals(root xmlhost.Cursor, group, tag string) (sourceOrdinals, error) {
	if !root.ChildByTag(group) {
		return nil, fmt.Errorf("missing AudioDefines/%s", group)
	}
	rows := make(sourceOrdinals)
	index := 0
	err := visitRows(root, tag, func(c xmlhost.Cursor) error {
		raw, err := c.NarrowText()
		if err != nil {
			return err
		}
		key := assets.CatalogCRC(fold(raw))
		if _, exists := rows[key]; !exists {
			rows[key] = index
		}
		index++
		return nil
	})
	return rows, err
}

func (rows sourceOrdinals) field(row xmlhost.Cursor, tag string) (int, error) {
	node, err := fieldNode(row, tag)
	if err != nil {
		return -1, err
	}
	raw, err := node.NarrowText()
	if err != nil {
		return -1, err
	}
	index, ok := rows[assets.CatalogCRC(fold(raw))]
	if !ok {
		return -1, nil
	}
	return index, nil
}

func readRecord(c xmlhost.Cursor, cat Category) (Record, error) {
	var r Record
	var err error
	if r.ScriptID, err = field(c, "ScriptID"); err != nil {
		return r, err
	}
	if cat == ThreeD {
		if r.SoundID, err = field(c, "SoundID"); err != nil {
			return r, err
		}
		r.SoundType, err = field(c, "SoundType")
	}
	return r, err
}

var ErrFamilyNotLoaded = errors.New("audio family not loaded")

func (c *Catalog) Lookup(cat Category, name string) (int32, error) {
	if strings.ContainsRune(name, 0) {
		return -1, errors.New("embedded NUL in audio script ID")
	}
	if cat == Infer {
		cat = ScriptCategory(name)
		if cat == Infer {
			return -1, nil
		}
	}
	if _, valid := schemas[cat]; !valid {
		return -1, fmt.Errorf("unsupported audio tag category %d", cat)
	}
	f, ok := c.families[cat]
	if !ok {
		return -1, fmt.Errorf("category %d: %w", cat, ErrFamilyNotLoaded)
	}
	if row, ok := f.first[fold(name)]; ok {
		return row, nil
	}
	return -1, nil
}

func (c *Catalog) Counts(cat Category) (rows, winners int) {
	f := c.families[cat]
	return len(f.rows), len(f.first)
}

func (c *Catalog) Record(cat Category, ordinal int32) (Record, bool) {
	f := c.families[cat]
	if ordinal < 0 || int(ordinal) >= len(f.rows) {
		return Record{}, false
	}
	return f.rows[ordinal], true
}
