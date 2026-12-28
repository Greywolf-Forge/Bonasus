// SPDX-License-Identifier: MIT
package nap

import "errors"

func (r *nifRecordReader) passivePropertyReceiver(kind string) (*currentPropertyLifetime, error) {
	if r.sourceStream == nil {
		return nil, nil
	}
	p := r.sourceStream.records[r.sourceRecord].property
	if p == nil || p.kind != kind || p.terminal {
		return nil, errors.New("SOURCE passive property Load has no live typed factory receiver")
	}
	return p, nil
}

func (r *nifRecordReader) readPassivePropertyFlags(p *currentPropertyLifetime, legacyMask uint16) (uint16, error) {
	flags, err := r.cursor.u16()
	if err != nil {
		return 0, err
	}
	if p != nil {
		p.flags, p.flagsKnown = flags, 0xffff
		if r.version < 0x0a000102 {
			p.flags &= legacyMask
		}
	}
	return flags, nil
}

func (s *currentSourceStream) linkPassiveProperty(record int) error {
	entry := &s.records[record]
	if entry.linked {
		return nil
	}
	p := entry.property
	if p == nil || p.terminal || !entry.baseRead {
		return errors.New("SOURCE passive property Link lacks its loaded physical receiver")
	}
	if err := s.linkObjectNETExtras(&p.extras, p.extraRefs); err != nil {
		return err
	}
	if err := s.linkPropertyController(p); err != nil {
		return err
	}
	p.baseLinked, entry.linked = true, true
	return nil
}
