// SPDX-License-Identifier: MIT
package audio

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/xmlhost"
)

const (
	loadResident = 0
	loadDynamic  = 1
	loadStream   = 2
)

type residentFamily struct {
	row      xmlhost.Cursor
	paths    []string
	payloads []residentPayload
	err      error
}

type residentPayload struct {
	data   []byte
	source assets.Source
	mp3    bool
	err    error
}

type residentReader struct{ *bytes.Reader }

func (*residentReader) Close() error { return nil }

func (r *residentFamily) load(b *Clips) error {
	if r.paths != nil || r.err != nil {
		return r.err
	}
	name, err := field(r.row, "Filename")
	if err == nil {
		r.paths, err = b.variants(name)
	}
	if err != nil {
		r.err = err
		return err
	}
	r.payloads = make([]residentPayload, len(r.paths))
	for i, path := range r.paths {
		p := &r.payloads[i]
		f, source, err := b.vfs.Open(path)
		if err != nil {
			p.err = err
			continue
		}
		p.source = source
		p.data, err = io.ReadAll(f)
		p.err = errors.Join(err, f.Close())
		p.mp3 = strings.HasSuffix(path, ".mp3")
	}
	return nil
}

func (p *residentPayload) borrow(spec clip) (clip, error) {
	if p.err != nil {
		return clip{}, p.err
	}
	spec.source = p.source
	if p.mp3 {
		spec.stream = &residentReader{bytes.NewReader(p.data)}
	} else {
		spec.data = p.data
	}
	return spec, nil
}

func (b *Clips) indexResident(key string, row xmlhost.Cursor) {
	kind, err := b.driver.loadTypes.field(row, "LoadType")
	if err != nil || kind != loadResident {
		return
	}
	flag, err := field(row, "bInGeneric")
	if err != nil || flag != "1" {
		return
	}
	family := &residentFamily{row: row}
	if b.resident == nil {
		b.resident = make(map[string]*residentFamily)
	}
	b.resident[key] = family
	b.context = append(b.context, family)
}

func (b *Clips) loadGeneric() {
	for _, family := range b.context {
		family.load(b)
	}
}

type missingSoundID struct{ id string }

func (e missingSoundID) Error() string { return fmt.Sprintf("missing SoundID %s", e.id) }

type scriptSource struct {
	name     string
	missing  *missingSoundID
	kind     int
	resident *residentFamily
}

func (b *Clips) scriptSource(row xmlhost.Cursor, spatial bool) (scriptSource, error) {
	id, err := field(row, "SoundID")
	if err != nil {
		return scriptSource{}, err
	}
	key := fold(id)
	sound, ok := b.sounds[key]
	if !ok {
		return scriptSource{missing: &missingSoundID{id}}, nil
	}
	name, err := field(sound, "Filename")
	if err != nil {
		return scriptSource{}, err
	}
	kind, err := b.driver.loadTypes.field(sound, "LoadType")
	if err != nil {
		return scriptSource{}, err
	}
	if spatial {
		if kind != loadResident && kind != loadDynamic {
			return scriptSource{}, fmt.Errorf("unavailable spatial LoadType ordinal %d", kind)
		}
		for _, tag := range []string{"bIsCompressed", "bInGeneric"} {
			value, err := field(sound, tag)
			if err != nil {
				return scriptSource{}, err
			}
			if value != "1" {
				return scriptSource{}, fmt.Errorf("unavailable %s=%s", tag, value)
			}
		}
	}
	source := scriptSource{name: name, kind: kind}
	if kind == loadResident {
		source.resident = b.resident[key]
		if source.resident == nil {
			return scriptSource{}, fmt.Errorf("resident AudioDefines entry %s outside generic context", id)
		}
	}
	return source, nil
}
