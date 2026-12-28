// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"io"
)

func (s *currentSourceStream) saveRegistered(writer io.Writer) error {
	if s == nil || s.issuer == nil || s.destroyed || !s.closed || writer == nil {
		return errors.New("SOURCE Save requires a constructed stream with a cleared table")
	}
	if !s.saveRegisterTemp.value.isNull() || s.saveTablePending || s.saveReserve != nil {
		return unsupportedCurrent("SOURCE Save cannot overwrite an interrupted Register frame")
	}
	s.saveWriter, s.saveIDs = writer, make(map[currentSourceRootReference]uint16)
	s.records, s.inline, s.inlineHighWater, s.inlineFactory = s.records[:0], false, 0, nil
	s.closed = false

	for i := 0; i < len(s.avRoots); i++ {
		if _, err := s.registerSaveObject(s.avRoots[i].value); err != nil {
			return err
		}
	}

	for _, b := range []byte("Gamebryo File Format, Version 20.0.0.4\n") {
		if err := s.saveByte(b); err != nil {
			return err
		}
	}
	if err := s.saveU32(currentKFSourceVersion); err != nil {
		return err
	}
	if err := s.saveByte(1); err != nil {
		return err
	}
	if err := s.saveU32(0); err != nil {
		return err
	}
	if err := s.saveU32(uint32(len(s.records))); err != nil {
		return err
	}
	if err := s.saveTypeTable(); err != nil {
		return err
	}

	for pass := 0; pass < 2; pass++ {
		for i := 0; i < len(s.records); i++ {
			ref, err := s.sourceRootReference(i, int32(i))
			if err != nil {
				return err
			}
			if _, err := currentSourceSaveRecord(ref); err != nil {
				return err
			}
			if ref.geometryData != nil {
				if err := currentSourceStaticTriNullGroup(ref.geometryData); err != nil {
					return err
				}
			}
		}
	}
	if err := s.saveU32(0); err != nil {
		return err
	}

	for i := 0; i < len(s.records); i++ {
		ref, err := s.sourceRootReference(i, int32(i))
		if err != nil {
			return err
		}
		if err := s.saveObject(ref); err != nil {
			return err
		}
	}
	if len(s.avRoots) > 65535 {
		return unsupportedCurrent("SOURCE Save footer exceeds the physical WORD count")
	}
	count := len(s.avRoots)
	if err := s.saveU32(uint32(count)); err != nil {
		return err
	}
	for i := 0; i < count; i++ {
		if i >= len(s.avRoots) {
			return unsupportedCurrent("SOURCE Save footer backing disappeared")
		}
		if err := s.saveLink(s.avRoots[i].value); err != nil {
			return err
		}
	}
	if err := s.cleanup(); err != nil {
		return err
	}
	s.records = s.records[:0]
	clear(s.saveIDs)
	return nil
}

func (s *currentSourceStream) saveTypeTable() error {
	names := make([]string, 0)
	ids := make(map[string]uint16)
	for i := 0; i < len(s.records); i++ {
		ref, err := s.sourceRootReference(i, int32(i))
		if err != nil {
			return err
		}
		entry, err := currentSourceSaveRecord(ref)
		if err != nil {
			return err
		}
		if _, ok := ids[entry.kind]; !ok {
			if len(names) >= 65535 {
				return unsupportedCurrent("SOURCE Save type table exceeds its WORD count")
			}
			ids[entry.kind] = uint16(len(names))
			names = append(names, entry.kind)
		}
	}
	if err := s.saveU16(uint16(len(names))); err != nil {
		return err
	}
	for _, name := range names {
		if err := s.saveCString(name); err != nil {
			return err
		}
	}
	for i := 0; i < len(s.records); i++ {
		ref, err := s.sourceRootReference(i, int32(i))
		if err != nil {
			return err
		}
		entry, err := currentSourceSaveRecord(ref)
		if err != nil {
			return err
		}
		id, ok := ids[entry.kind]
		if !ok {
			return unsupportedCurrent("SOURCE Save reached a type missing from its native lookup; unknown WORD is not fabricated")
		}
		if err := s.saveU16(id); err != nil {
			return err
		}
	}
	return nil
}

type currentSourceSaveReserve struct {
	old                    []currentSourceRecord
	copyIndex, deleteIndex int
}

func currentSaveRecordReference(r *currentSourceRecord) currentSourceRootReference {
	return currentSourceRootReference{av: r.av, property: r.property, controller: r.controller, sequence: r.sequence, interpolator: r.interpolator,
		stringPalette: r.stringPalette, scalar: r.scalar, point3: r.point3, keyData: r.keyData,
		transformData: r.transformData, uvData: r.uvData, compactData: r.compactData, compactBasis: r.compactBasis, extra: r.extra, palette: r.palette, pixels: r.pixels, texture: r.texture, geometryData: r.geometryData, skinData: r.skinData}
}
func (s *currentSourceStream) reserveSaveRecords(capacity int) error {
	if s.saveReserve != nil {
		return unsupportedCurrent("SOURCE Save has an interrupted table reserve")
	}
	if capacity > 65535 || capacity < len(s.records) {
		return unsupportedCurrent("SOURCE Save reserve exceeds qualified WORD growth")
	}
	frame := &currentSourceSaveReserve{old: s.records[:cap(s.records)], deleteIndex: cap(s.records)}
	s.saveReserve = frame

	s.records = make([]currentSourceRecord, len(s.records), capacity)
	for frame.copyIndex < len(s.records) {
		i := frame.copyIndex
		s.records[i] = frame.old[i]
		ref := currentSaveRecordReference(&s.records[i])
		s.saveTablePending = true
		if err := ref.retain(); err != nil {
			return err
		}
		s.saveTablePending = false
		frame.copyIndex++
	}
	for frame.deleteIndex > 0 {

		ref := currentSaveRecordReference(&frame.old[frame.deleteIndex-1])
		if err := ref.release(); err != nil {
			return err
		}
		frame.deleteIndex--
	}
	frame.old = nil
	s.saveReserve = nil
	return nil
}
