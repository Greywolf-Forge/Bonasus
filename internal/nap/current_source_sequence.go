// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

const (
	currentKFSourceVersion     = 0x14000004
	currentKFSource102Version  = 0x0a020000
	currentKFSource101Version  = 0x0a010000
	currentKFSource1001Version = 0x0a000100
)

func isCurrentKFSourceVersion(version uint32) bool {
	return version == currentKFSourceVersion || version == currentKFSource102Version || isCurrentLegacyKFSourceVersion(version)
}

func isCurrentLegacyKFSourceVersion(version uint32) bool {
	return version == currentKFSource1001Version || version == currentKFSource101Version
}

func isCurrentPhysicalSequenceKind(kind string, version uint32) bool {
	return isCurrentKFSourceVersion(version) && (kind == "NiControllerSequence" || kind == "NiStringPalette")
}

func isCurrentKFSourceKind(kind string, version uint32) bool {
	return isCurrentKFSourceVersion(version) &&
		(isCurrentPhysicalSequenceKind(kind, version) || isCurrentPhysicalAnimationKind(kind) ||
			isCurrentPhysicalKeyDataKind(currentSourceKeyDataKind(kind, version)) || isCurrentExtraKind(kind))
}

func (s *currentSourceStream) constructSequence(record int, kind string) error {
	r := &s.records[record]
	switch kind {
	case "NiControllerSequence":
		p := newCurrentControllerSequence()
		p.bindNameProcess(s.issuer)
		p.record = record
		if err := p.retain(); err != nil {
			return err
		}
		r.sequence = p
		if err := p.retain(); err != nil {
			return err
		}
		return p.release()
	case "NiStringPalette":
		p := newCurrentStringPalette()
		p.record = record
		if err := p.retain(); err != nil {
			return err
		}
		r.stringPalette = p
		if err := p.retain(); err != nil {
			return err
		}
		return p.release()
	}
	return errors.New("SOURCE sequence factory kind is not qualified")
}

func (s *currentSourceStream) cleanupSequence(record int) error {
	r := &s.records[record]
	if r.sequence != nil {
		if r.sequence.legacy != nil && r.sequence.legacy.post != nil {
			return unsupportedCurrent("SOURCE table cleanup reached an unfinished legacy Sequence PostLink frame")
		}
		if err := r.sequence.release(); err != nil {
			return err
		}
		r.sequence = nil
	}
	if r.stringPalette != nil {
		if err := r.stringPalette.release(); err != nil {
			return err
		}
		r.stringPalette = nil
	}
	return nil
}

func (r *nifRecordReader) readCurrentSequenceRecord(kind string) error {
	s := r.sourceStream
	if s == nil || r.sourceRecord < 0 || r.sourceRecord >= len(s.records) {
		return errors.New("SOURCE sequence Load has no physical factory receiver")
	}
	entry := &s.records[r.sourceRecord]
	c := kfReader{kfmReader: kfmReader{nifPayload: *r.cursor}, recordCount: r.recordCount, version: r.version}
	start := c.offset
	v := KFRecord{Type: kind, Version: r.version}
	var err error
	switch kind {
	case "NiControllerSequence":
		if entry.sequence == nil {
			return errors.New("SOURCE Sequence lost factory pointer")
		}
		if isCurrentLegacyKFSourceVersion(r.version) {
			v.Sequence, err = s.loadLegacyControllerSequence(&c, r, entry.sequence)
		} else {
			v.Sequence, err = s.loadControllerSequence(&c, entry.sequence)
		}
	case "NiStringPalette":
		if entry.stringPalette == nil {
			return errors.New("SOURCE StringPalette lost factory pointer")
		}
		v.Palette, err = loadCurrentStringPalette(&c, entry.stringPalette)
		v.PaletteUsed = entry.stringPalette.used
	default:
		return errors.New("invalid physical sequence loader")
	}

	r.cursor.offset = c.offset
	r.references = append(r.references, c.references...)
	if err != nil {
		return err
	}
	if c.err != nil {
		return c.err
	}
	v.Start, v.End, v.References = uint32(start), uint32(c.offset), c.references
	r.animation = &v
	entry.loaded = true
	return nil
}

func currentSequenceString(r *kfReader) (string, bool, error) {
	n := int32(r.word())
	if r.err != nil {
		return "", false, r.err
	}
	if n <= 0 {
		return "", false, nil
	}
	b, err := r.take(int(n))
	if err != nil {
		r.err = err
		return "", false, err
	}
	return string(b), true, nil
}

func (s *currentSourceStream) loadSequencePointer(r *kfReader, role string, slot interface {
	Set(currentSourceRootReference) error
}) (int32, error) {
	id := r.refRole(role)
	if r.err != nil {
		return id, r.err
	}
	value, err := s.sourceRootReference(-1, id)
	if err != nil {
		return id, fmt.Errorf("SOURCE %s immediate reference: %w", role, err)
	}
	return id, slot.Set(value)
}

func (s *currentSourceStream) loadControllerSequence(r *kfReader, p *currentControllerSequence) (*KFSequence, error) {
	wire := &KFSequence{Text: -1, Manager: -1, Palette: -1}
	name, present, err := currentSequenceString(r)
	if err != nil {
		return nil, err
	}
	wire.Name = name
	if err := p.loadName(false, name, present); err != nil {
		return nil, err
	}
	count := r.word()
	if r.err != nil {
		return nil, r.err
	}
	p.count = uint16(count)
	grow := r.word()
	if r.err != nil {
		return nil, r.err
	}
	p.grow, wire.ArrayGrowBy = uint16(grow), grow
	p.blocks = make([]currentSequenceBlock, int(p.count))
	p.blocksAllocated = true
	for j := range p.blocks {
		p.blocks[j].blendIndex = 0xff
	}
	p.descriptors = make([]currentSequenceDescriptor, int(p.count))
	p.descriptorsAllocated = true
	for j := range p.descriptors {
		p.descriptors[j].offsets = [5]uint16{0xffff, 0xffff, 0xffff, 0xffff, 0xffff}
	}
	wire.Blocks = make([]KFBlock, int(p.count))
	for j := range p.blocks {
		b, d, w := &p.blocks[j], &p.descriptors[j], &wire.Blocks[j]
		w.Interpolator, w.Controller, w.Palette, w.BlendInterpolator = -1, -1, -1, -1
		w.Interpolator, err = s.loadSequencePointer(r, fmt.Sprintf("block[%d].interpolator", j), &b.input)
		if err != nil {
			return nil, err
		}
		w.Controller, err = s.loadSequencePointer(r, fmt.Sprintf("block[%d].controller", j), &b.controller)
		if err != nil {
			return nil, err
		}
		w.Palette, err = s.loadSequencePointer(r, fmt.Sprintf("block[%d].palette", j), &d.palette)
		if err != nil {
			return nil, err
		}
		for k := range d.offsets {
			offset := r.word()
			if r.err != nil {
				return nil, r.err
			}
			d.offsets[k], w.Offsets[k] = uint16(offset), offset
		}
	}
	weight := r.f()
	if r.err != nil {
		return nil, r.err
	}
	p.time.weight, wire.Weight = weight, weight
	text := r.refRole("text-keys")
	if r.err != nil {
		return nil, r.err
	}
	p.textRecord, wire.Text = text, text
	cycle := r.word()
	if r.err != nil {
		return nil, r.err
	}
	p.cycle, wire.Cycle = cycle, cycle
	frequency := r.f()
	if r.err != nil {
		return nil, r.err
	}
	p.frequency, wire.Frequency = frequency, frequency
	if r.version < 0x0a030001 {

		phase := r.f()
		if r.err != nil {
			return nil, r.err
		}
		wire.Phase = phase
	}
	start := r.f()
	if r.err != nil {
		return nil, r.err
	}
	p.start, wire.Start = start, start
	stop := r.f()
	if r.err != nil {
		return nil, r.err
	}
	p.stop, wire.Stop = stop, stop
	manager := r.refRole("manager")
	if r.err != nil {
		return nil, r.err
	}
	p.managerRecord, wire.Manager = manager, manager
	name, present, err = currentSequenceString(r)
	if err != nil {
		return nil, err
	}
	wire.RootName = name
	if err := p.loadName(true, name, present); err != nil {
		return nil, err
	}
	wire.Palette, err = s.loadSequencePointer(r, "string-palette", &p.palette)
	if err != nil {
		return nil, err
	}
	p.loaded = true
	return wire, nil
}

func loadCurrentStringPalette(r *kfReader, p *currentStringPalette) (string, error) {
	length := r.word()
	if r.err != nil {
		return "", r.err
	}
	p.length = length
	if length != 0 {

		p.buffer = &currentStringPaletteBuffer{size: length}
		raw, err := r.take(int(length))
		if err != nil {
			r.err = err
			return "", err
		}
		p.buffer.bytes = append([]byte(nil), raw...)
		p.buffer.read = true
	}
	used := r.word()
	if r.err != nil {
		return "", r.err
	}
	p.used, p.loaded = used, true
	if p.buffer == nil {
		return "", nil
	}
	return string(p.buffer.bytes), nil
}

func (s *currentSourceStream) linkSequenceRecord(record int) error {
	entry := &s.records[record]
	if p := entry.stringPalette; p != nil {
		if !p.loaded {
			return errors.New("SOURCE StringPalette Link precedes complete Load")
		}
		p.linked, entry.linked = true, true
	}
	p := entry.sequence
	if p == nil || p.linked {
		return nil
	}
	if !p.loaded {
		return errors.New("SOURCE Sequence Link precedes complete Load")
	}
	text, err := s.sourceRootReference(-1, p.textRecord)
	if err != nil {
		return err
	}
	if err := p.text.Set(text); err != nil {
		return err
	}
	if isCurrentLegacyKFSourceVersion(s.version) {
		if err := s.linkLegacyControllerSequence(p); err != nil {
			return err
		}
		p.linked, entry.linked = true, true
		return nil
	}
	manager, err := s.sourceRootReference(-1, p.managerRecord)
	if err != nil {
		return err
	}
	p.sourceManager = manager
	p.manager = nil
	if manager.controller != nil {
		p.manager = manager.controller.manager
	}
	p.linked, entry.linked = true, true
	return nil
}

func (s *currentSourceStream) postLinkSequenceRecord(record int) error {
	entry := &s.records[record]
	if p := entry.stringPalette; p != nil {
		if !p.linked {
			return errors.New("SOURCE StringPalette PostLink precedes Link")
		}
		p.postLinked = true
	}
	if p := entry.sequence; p != nil {
		if !p.linked {
			return errors.New("SOURCE Sequence PostLink precedes Link")
		}
		if isCurrentLegacyKFSourceVersion(s.version) {
			if err := postLinkLegacyControllerSequence(p); err != nil {
				return err
			}
		}

		p.postLinked = true
	}
	return nil
}
