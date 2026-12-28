// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentLegacyEmitterData struct {
	life          currentAnimationLifetime
	record        int
	birth, active currentLegacyEmitterKeys
	loaded        bool
	pending       *currentLegacyEmitterLoad
}

type currentLegacyEmitterKeys struct {
	count         uint32
	mode          uint32
	buffer        *KFTrack
	stride        uint8
	strideKnown   bool
	freed         bool
	floatTCB      []currentFloatTCB
	floatTCBKnown []uint8
}

type currentLegacyEmitterLoad struct {
	phase       string
	count, mode uint32
	stride      uint8
	strideKnown bool
	buffer      *KFTrack
	keyWords    uint8

	floatTCB      []currentFloatTCB
	floatTCBKnown []uint8
}

func (s *currentSourceStream) constructLegacyEmitterData(record int) error {
	if s.version != 0x0a010000 {
		return unsupportedCurrent("SOURCE EmitterData factory is qualified only for exact10.1.0.0")
	}
	d := &currentLegacyEmitterData{life: currentAnimationLifetime{kind: "NiPSysEmitterCtlrData"}, record: record}
	if err := d.retain(); err != nil {
		return err
	}
	s.records[record].legacyEmitterData = d
	if err := d.retain(); err != nil {
		return err
	}
	return d.release()
}

func (d *currentLegacyEmitterData) retain() error {
	if d == nil {
		return nil
	}
	return d.life.retain()
}

func (d *currentLegacyEmitterData) release() error {
	if d == nil {
		return nil
	}
	return d.life.release(func() error {
		if d.pending != nil {
			return unsupportedCurrent("SOURCE EmitterData terminal cannot unwind a retained Load frame")
		}

		if d.life.phase == 0 {
			if d.birth.buffer != nil {
				if _, err := currentKeyDataStride("NiFloatData", d.birth.mode); err != nil {
					return err
				}
				d.birth.freed = true
			}
			d.life.phase = 1
		}
		if d.life.phase == 1 {
			if d.active.buffer != nil {
				if _, err := currentKeyDataStride("NiBoolData", d.active.mode); err != nil {
					return err
				}
				d.active.freed = true
			}
			d.life.phase = 2
		}
		d.life.retired = true
		return nil
	})
}

func (s *currentSourceStream) cleanupLegacyEmitterData(record int) error {
	r := &s.records[record]
	if r.legacyEmitterData != nil {
		if r.legacyEmitterData.pending != nil {
			return unsupportedCurrent("SOURCE table cleanup cannot unwind a retained EmitterData Load frame")
		}
		if err := r.legacyEmitterData.release(); err != nil {
			return err
		}
		r.legacyEmitterData = nil
	}
	return nil
}

func (r *nifRecordReader) readCurrentLegacyEmitterData() error {
	s := r.sourceStream
	if s == nil || r.version != 0x0a010000 || r.sourceRecord < 0 || r.sourceRecord >= len(s.records) {
		return unsupportedCurrent("SOURCE legacy EmitterData Load requires its exact10.1 factory table")
	}
	d := s.records[r.sourceRecord].legacyEmitterData
	if d == nil || d.life.kind != "NiPSysEmitterCtlrData" || d.loaded || d.pending != nil || d.life.terminal || d.life.snapshot {
		return errors.New("SOURCE legacy EmitterData Load lost its fresh factory receiver")
	}
	c := kfReader{kfmReader: kfmReader{nifPayload: *r.cursor}, recordCount: r.recordCount, version: r.version}
	start := c.offset
	wire, err := loadCurrentLegacyEmitterData(&c, d)
	r.cursor.offset = c.offset
	if err != nil {
		return err
	}
	r.animation = &KFRecord{Type: "NiPSysEmitterCtlrData", Version: r.version,
		Start: uint32(start), End: uint32(c.offset), EmitterData: wire}
	return nil
}

func loadCurrentLegacyEmitterData(r *kfReader, d *currentLegacyEmitterData) (*KFEmitterControllerData, error) {
	frame := &currentLegacyEmitterLoad{phase: "birth-count"}
	d.pending = frame
	wire := &KFEmitterControllerData{Active: KFTrack{Mode: 1, ImplicitMode: true, Keys: []KFKey{}}}
	frame.count = r.word()
	if r.err != nil {
		return nil, r.err
	}
	if frame.count != 0 {
		frame.phase = "birth-mode"
		frame.mode = r.word()
		if r.err != nil {
			return nil, r.err
		}
		frame.phase = "birth-stride"
		stride, err := currentKeyDataStride("NiFloatData", frame.mode)
		if err != nil {
			return nil, err
		}
		frame.stride, frame.strideKnown = stride, true
		frame.phase = "birth-load"
		frame.buffer = &KFTrack{Mode: frame.mode}
		for j := uint32(0); j < frame.count; j++ {
			frame.buffer.Keys = append(frame.buffer.Keys, KFKey{})
			key := &frame.buffer.Keys[len(frame.buffer.Keys)-1]
			frame.keyWords = 0
			fields := []*float32{&key.Time, &key.Value[0]}
			if frame.mode == 2 {
				fields = append(fields, &key.In[0], &key.Out[0])
			} else if frame.mode == 3 {
				fields = append(fields, &key.TCB[0], &key.TCB[1], &key.TCB[2])
			}
			for _, field := range fields {
				value := r.f()
				if r.err != nil {
					return nil, r.err
				}
				*field = value
				frame.keyWords++
			}
		}
		frame.phase = "birth-fill"
		if frame.mode == 3 {
			if err := fillCurrentLegacyEmitterTCB(frame); err != nil {
				return nil, err
			}
		}
		d.birth = currentLegacyEmitterKeys{count: frame.count, mode: frame.mode, buffer: frame.buffer,
			stride: stride, strideKnown: true, floatTCB: frame.floatTCB, floatTCBKnown: frame.floatTCBKnown}
		wire.BirthRate = *frame.buffer
	}

	*frame = currentLegacyEmitterLoad{phase: "active-count"}
	frame.count = r.word()
	if r.err != nil {
		return nil, r.err
	}
	if frame.count != 0 {

		frame.mode, frame.stride, frame.strideKnown = 5, 8, true
		frame.phase = "active-load"
		frame.buffer = &KFTrack{Mode: 5, ImplicitMode: true}
		for j := uint32(0); j < frame.count; j++ {
			frame.buffer.Keys = append(frame.buffer.Keys, KFKey{})
			key := &frame.buffer.Keys[len(frame.buffer.Keys)-1]
			frame.keyWords = 0
			at := r.f()
			if r.err != nil {
				return nil, r.err
			}
			key.Time, frame.keyWords = at, 1
			value := r.byte()
			if r.err != nil {
				return nil, r.err
			}
			if value != 0 {
				key.Value[0] = 1
			}
			frame.keyWords = 2

			wireKey := KFKey{Time: at}
			wireKey.Value[0] = float32(value)
			wire.Active.Keys = append(wire.Active.Keys, wireKey)
		}
		frame.phase = "active-fill"
		d.active = currentLegacyEmitterKeys{count: frame.count, mode: 5, buffer: frame.buffer, stride: 8, strideKnown: true}
	}
	d.loaded, d.pending = true, nil
	return wire, nil
}

func fillCurrentLegacyEmitterTCB(frame *currentLegacyEmitterLoad) error {
	return fillCurrentFloatTCB(frame.buffer.Keys, &frame.floatTCB, &frame.floatTCBKnown)
}
