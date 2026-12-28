// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type currentAVPaletteLoad struct {
	remaining                uint32
	rawName                  *currentRawCString
	name                     string
	namePresent, namePending bool
}

func (f *currentAVPaletteLoad) observeName(pending bool) {
	f.name, f.namePresent, f.namePending = "", f.rawName != nil, pending
	if f.rawName != nil && !f.rawName.freed {
		f.name = currentPhysicalPaletteName(string(f.rawName.known))
	}
}

func (s *currentSourceStream) constructAVPalette(record int) error {
	p := newCurrentPhysicalAVPalette(nil)
	if err := p.retain(); err != nil {
		return err
	}
	s.records[record].avPalette = p
	if err := p.retain(); err != nil {
		return err
	}
	return p.release()
}

func (s *currentSourceStream) cleanupAVPalette(record int) error {
	entry := &s.records[record]
	if frame := entry.avPaletteLoad; frame != nil && frame.rawName != nil {
		return unsupportedCurrent("SOURCE AV Palette Load retains its interrupted name allocation")
	}
	if entry.avPalette != nil {
		if err := entry.avPalette.release(); err != nil {
			return err
		}
		entry.avPalette = nil
	}
	return nil
}

func (s *currentSourceStream) paletteAV(record int32) (*plotCurrentAV, error) {
	if record == -1 {
		return nil, nil
	}
	if record < 0 || int(record) >= len(s.records) {
		return nil, errors.New("SOURCE Palette AV reference outside physical table")
	}
	value := s.records[record].av
	if value == nil {
		return nil, unsupportedCurrent("SOURCE Palette AV reference lacks its typed physical allocation")
	}
	return value, nil
}

func (r *nifRecordReader) readCurrentAVPaletteRecord() error {
	s := r.sourceStream
	if s == nil || r.sourceRecord < 0 || r.sourceRecord >= len(s.records) {
		return errors.New("SOURCE Palette Load lacks its table")
	}
	entry := &s.records[r.sourceRecord]
	p := entry.avPalette
	if p == nil || p.life.terminal || entry.avPaletteLoad != nil {
		return unsupportedCurrent("SOURCE Palette Load lacks its fresh physical receiver")
	}
	f := nifFields{r: r}
	start := r.cursor.offset

	if r.version >= 0x05000006 && r.version < 0x0a010072 {
		f.word()
	}
	if f.err != nil {
		return f.err
	}
	wire := &KFObjectPalette{Scene: -1}
	wire.Scene = f.ref("scene")
	if f.err != nil {
		return f.err
	}
	scene, err := s.paletteAV(wire.Scene)
	if err != nil {
		return err
	}
	p.scene = scene
	count := f.word()
	if f.err != nil {
		return f.err
	}
	frame := &currentAVPaletteLoad{remaining: count}
	entry.avPaletteLoad = frame
	for index := uint32(0); index < count; index++ {
		frame.remaining--
		frame.rawName = nil
		frame.observeName(false)
		raw := f.rawCString(&frame.rawName, frame.observeName)
		if f.err != nil {
			return f.err
		}
		id := f.ref(fmt.Sprintf("object[%d]", index))
		if f.err != nil {
			return f.err
		}
		if frame.rawName != nil && id != -1 {
			value, err := s.paletteAV(id)
			if err != nil {
				return err
			}
			if err := p.setCString(frame.rawName, value); err != nil {
				return err
			}
		}

		if err := frame.rawName.release(); err != nil {
			return err
		}
		wire.Objects = append(wire.Objects, KFObjectPaletteEntry{Name: raw, Object: id})
	}
	entry.avPaletteLoad = nil
	entry.loaded = true
	r.animation = &KFRecord{Type: "NiDefaultAVObjectPalette", Version: r.version,
		Start: uint32(start), End: uint32(r.cursor.offset), References: r.references, ObjectPalette: wire}
	return nil
}
