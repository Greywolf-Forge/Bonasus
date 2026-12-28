// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *currentSourceStream) constructKeyData(record int, kind string) error {
	d, err := newCurrentKeyData(kind)
	if err != nil {
		return err
	}
	d.record = record
	if err := d.retain(); err != nil {
		return err
	}
	s.records[record].keyData = d
	if err := d.retain(); err != nil {
		return err
	}
	return d.release()
}
func (s *currentSourceStream) cleanupKeyData(record int) error {
	r := &s.records[record]
	if r.keyData != nil {
		if r.keyData.pending != nil && r.keyData.pending.floating != nil {
			return unsupportedCurrent("SOURCE table cleanup cannot unwind a retained Float Load/Fill frame")
		}
		if err := r.keyData.release(); err != nil {
			return err
		}
		r.keyData = nil
	}
	return nil
}
func (r *nifRecordReader) readCurrentKeyData(kind string) error {
	if r.sourceStream == nil || r.sourceRecord < 0 || r.sourceRecord >= len(r.sourceStream.records) {
		return errors.New("SOURCE key Data Load has no factory table")
	}
	d := r.sourceStream.records[r.sourceRecord].keyData
	physical := currentSourceKeyDataKind(kind, r.version)
	if d == nil || d.life.kind != physical || d.loaded || d.pending != nil {
		return errors.New("SOURCE key Data Load lost its exact factory receiver")
	}
	c := kfReader{kfmReader: kfmReader{nifPayload: *r.cursor}, recordCount: r.recordCount, version: r.version}
	start := c.offset
	track, err := loadCurrentKeyData(&c, d)
	r.cursor.offset = c.offset
	if err != nil {
		return err
	}

	wire := *track
	switch physical {
	case "NiFloatData":
		r.floatData = &wire
	case "NiBoolData":
		r.boolKeys = &wire
	case "NiColorData":
		r.colorKeys = &wire
	case "NiPosData":
		r.position = &wire
	}
	r.animation = &KFRecord{Type: kind, Version: r.version, Start: uint32(start), End: uint32(c.offset), Track: &wire}
	return nil
}
func loadCurrentKeyData(r *kfReader, d *currentKeyData) (*KFTrack, error) {
	if d.life.kind == "NiFloatData" {
		return loadCurrentPhysicalFloatData(r, d)
	}
	start := r.offset
	count := r.word()
	if r.err != nil {
		return nil, r.err
	}
	if count == 0 {

		d.loaded = true
		return &d.track, nil
	}
	mode := uint32(5)
	legacyBool := d.life.kind == "NiBoolData" && r.formatVersion() <= 0x0a010067
	if !legacyBool {
		mode = r.word()
		if r.err != nil {
			return nil, r.err
		}
	}
	stride, err := currentKeyDataStride(d.life.kind, mode)
	if err != nil {
		return nil, err
	}
	if d.life.kind != "NiColorData" {

		d.stride, d.strideKnown = stride, true
	}
	d.pending = &currentTransformKeyLoad{component: d.life.kind, count: count, mode: mode}
	var track KFTrack
	if d.life.kind == "NiBoolData" {

		track.Mode, track.ImplicitMode = mode, legacyBool
		for j := uint32(0); j < count && r.err == nil; j++ {
			key := KFKey{Time: r.f()}
			if r.err != nil {
				break
			}
			if r.byte() != 0 {
				key.Value[0] = 1
			}
			track.Keys = append(track.Keys, key)
		}
	} else {
		r.offset = start
		dim := 1
		if d.life.kind == "NiColorData" {
			dim = 4
		} else if d.life.kind == "NiPosData" {
			dim = 3
		}
		track = r.componentKeys(dim, d.life.kind == "NiBoolData", false)
	}
	if r.err != nil {
		return nil, r.err
	}

	var point3 *currentPoint3Source
	if d.life.kind == "NiPosData" {

		point3, err = prepareCurrentPoint3(-1, [3]float32{}, &track)
		if err != nil {
			return nil, err
		}
	}
	d.track = track
	if point3 != nil {
		point3.keys = &d.track
		d.point3Source = point3
	}
	d.payloadPresent = true
	d.stride, d.strideKnown = stride, true
	d.pending = nil
	d.loaded = true
	return &d.track, nil
}
