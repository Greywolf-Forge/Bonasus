// SPDX-License-Identifier: MIT
package audio

import (
	"fmt"
	"strconv"

	"bonasusx5/internal/xmlhost"
)

type soundscapeElement struct {
	play Play
	err  error
}

type soundscapeScript struct {
	id       string
	volume   soundRange
	elements []soundscapeElement
	err      error
}

func (b *Clips) soundscape(play Play) (*soundscapeScript, error) {
	if play.Category != Soundscape || play.Ordinal < 0 {
		return nil, fmt.Errorf("invalid soundscape request %+v", play)
	}
	if b.soundscapes == nil {
		if err := b.readSoundscapes(); err != nil {
			return nil, err
		}
	}
	if int(play.Ordinal) >= len(b.soundscapes) {
		return nil, fmt.Errorf("soundscape ordinal %d unavailable", play.Ordinal)
	}
	s := &b.soundscapes[play.Ordinal]
	if s.err != nil {
		return nil, s.err
	}
	if fold(s.id) != fold(play.ScriptID) {
		return nil, fmt.Errorf("soundscape %d identity does not match %q", play.Ordinal, play.ScriptID)
	}
	return s, nil
}

func (b *Clips) readSoundscapes() error {
	if err := b.readSpatialRows(); err != nil {
		return err
	}
	tags := Catalog{families: make(map[Category]family)}
	for _, cat := range []Category{TwoD, ThreeD} {
		rows := b.rows
		if cat == ThreeD {
			rows = b.spatialRows
		}
		f := family{first: make(map[string]int32, len(rows)), rows: make([]Record, 0, len(rows))}
		for _, row := range rows {
			if err := f.add(row, cat); err != nil {
				return fmt.Errorf("%s: %w", schemas[cat].file, err)
			}
		}
		tags.families[cat] = f
	}
	schema := schemas[Soundscape]
	var doc xmlhost.Cursor
	if err := doc.LoadWithCodePage(b.vfs, schema.file, b.cp); err != nil {
		return err
	}
	if doc.Tag() != schema.root {
		return fmt.Errorf("invalid %s root", schema.file)
	}
	scripts := make([]soundscapeScript, 0)
	if err := visitRows(doc, schema.record, func(row xmlhost.Cursor) error {
		s, err := readSoundscape(row, &tags)
		if err != nil {
			s.err = fmt.Errorf("%s row %d: %w", schema.file, len(scripts), err)
		}
		scripts = append(scripts, s)
		return nil
	}); err != nil {
		return err
	}
	b.soundscapes = scripts
	return nil
}

func readSoundscape(row xmlhost.Cursor, tags *Catalog) (soundscapeScript, error) {
	var s soundscapeScript
	var err error
	if s.id, err = field(row, "ScriptID"); err != nil {
		return s, err
	}
	for i, tag := range []string{"iMinVolume", "iMaxVolume"} {
		raw, e := field(row, tag)
		if e != nil {
			return s, e
		}
		n, e := strconv.ParseInt(raw, 10, 32)
		if e != nil || n < 0 || n > 100 {
			return s, fmt.Errorf("%s has invalid %s=%q", s.id, tag, raw)
		}
		s.volume[i] = int32(n)
	}
	if s.volume[0] > s.volume[1] {
		return s, fmt.Errorf("%s has inverted volume range", s.id)
	}
	if row.Child() {
		for {
			if !row.IsComment() && row.Tag() == "SoundscapeElement" {
				p, e := readSoundscapeElement(row, tags)
				s.elements = append(s.elements, soundscapeElement{p, e})
			}
			if !row.Next() {
				break
			}
		}
	}
	return s, nil
}

func readSoundscapeElement(row xmlhost.Cursor, tags *Catalog) (Play, error) {
	kind, err := field(row, "ScriptType")
	if err != nil {
		return Play{}, err
	}
	var cat Category
	var pos [3]float32
	switch fold(kind) {
	case "2D":
		cat = TwoD
	case "3D":
		cat = ThreeD
		pos = [3]float32{-1, -1, -1}
	default:
		return Play{}, fmt.Errorf("unknown SoundscapeElement type %q", kind)
	}
	id, err := field(row, "ScriptID")
	if err != nil {
		return Play{}, err
	}
	ordinal, err := tags.Lookup(cat, id)
	if err != nil {
		return Play{}, err
	}
	p, ok, err := tags.play(cat, ordinal, pos)
	if err != nil {
		return Play{}, err
	}
	if !ok {
		return Play{}, fmt.Errorf("unknown %s soundscape child %q", kind, id)
	}
	return p, nil
}
