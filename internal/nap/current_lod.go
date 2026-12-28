// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentLODState struct {
	enabled           bool
	data              *currentRangeLODData
	dataRetainPending bool
}

func (n *plotCurrentAV) initCurrentLOD() {
	n.initCurrentSwitch()
	n.switchState.selected = 0
	n.lod = &currentLODState{enabled: true}
}

func (r *nifRecordReader) readCurrentSwitchFields(f *nifFields, v *NIFLODSource, kind string) error {
	var node *plotCurrentAV
	var entry *currentSourceRecord
	if s := r.sourceStream; s != nil {
		if s.closed || s.version != r.version || r.sourceRecord != s.loadIndex ||
			r.sourceRecord < 0 || r.sourceRecord >= len(s.records) {
			return errors.New("SOURCE Switch Load has no reached stream receiver")
		}
		entry = &s.records[r.sourceRecord]
		node = entry.av
		if entry.kind != kind || !entry.avOwned || node == nil || node.origin != nil ||
			node.record == nil || node.record.Type != kind || node.switchState == nil ||
			(kind == "NiLODNode" && node.lod == nil) {
			return unsupportedCurrent("SOURCE Switch Load lacks its physical factory/table owner")
		}
		if err := node.liveCurrentSwitch(); err != nil {
			return err
		}
	}
	v.Flags = 3
	if r.version >= 0x0a000102 {
		v.Flags = f.half()
		if f.err != nil {
			return f.err
		}
		if node != nil {
			node.switchState.flags = v.Flags
		}
	}
	v.ActiveChild = f.word()
	if f.err != nil {
		return f.err
	}
	if node != nil {
		node.switchState.selected = int(int32(v.ActiveChild))
	}
	if kind == "NiSwitchNode" {
		return nil
	}
	if r.version < 0x0a00010c {
		if node == nil {
			return nil
		}

		data := newCurrentRangeLODData(r.sourceStream.issuer.ConstructionProfile())
		if err := data.load(f, v); err != nil {
			return err
		}
		entry.lodDataRead = true
		return node.lod.setData(data)
	}
	v.Data = f.ref("lod-data")
	if f.err == nil && entry != nil {
		entry.lodDataRef, entry.lodDataRead = v.Data, true
	}
	return f.err
}

func (s *currentSourceStream) linkCurrentLODRecord(record int) error {
	e := &s.records[record]
	if e.kind != "NiLODNode" {
		return nil
	}
	if e.av == nil || e.av.lod == nil || !e.linked || !e.lodDataRead {
		return errors.New("SOURCE NiLOD Link lacks its actual Node prefix or Data queue")
	}
	if s.version < 0x0a00010c {
		e.lodLinked = true
		return nil
	}
	var data *currentRangeLODData
	if ref := e.lodDataRef; ref != -1 {
		if ref < 0 || int(ref) >= len(s.records) || s.records[ref].kind != "NiRangeLODData" || s.records[ref].rangeLOD == nil {
			return unsupportedCurrent("SOURCE NiLOD Data reference %d requires its physical LODData owner", ref)
		}
		data = s.records[ref].rangeLOD
		if err := data.physical(); err != nil {
			return err
		}
		if !data.loaded {
			return errors.New("SOURCE NiLOD Data was not loaded before Link")
		}
	}
	if err := e.av.lod.setData(data); err != nil {
		return err
	}
	e.lodLinked = true
	return nil
}

func (s *currentSourceStream) postLinkCurrentSwitchRecord(record int) error {
	e := &s.records[record]
	if e.kind != "NiSwitchNode" && e.kind != "NiLODNode" {
		return nil
	}
	if !s.linkComplete || !e.linked || e.av == nil || !e.av.extras.physical || !e.av.extras.linked ||
		(e.kind == "NiLODNode" && !e.lodLinked) {
		return errors.New("SOURCE Switch PostLink lacks its complete physical Link")
	}
	if s.version < 0x0500000b {
		return unsupportedCurrent("SOURCE Switch PostLink requires the legacy Extra chain conversion")
	}
	for _, extra := range e.av.extras.slots {
		if extra != nil && extra.kind == "NiVertWeightsExtraData" {
			return unsupportedCurrent("SOURCE Switch PostLink requires actual NiVertWeightsExtraData removal")
		}
	}
	return nil
}

func destroyCurrentLODNode(node *plotCurrentAV, state *currentAVLifetime) error {
	if node.lod == nil {
		return unsupportedCurrent("CURRENT NiLOD terminal lacks its physical derived bank")
	}
	if state.phase == "typed-destructor" {
		state.phase = "lod-data"
	}
	if state.phase == "lod-data" {
		if err := node.lod.finishDataRetain(); err != nil {
			return err
		}
		if err := node.lod.data.release(); err != nil {
			return err
		}
		state.phase = "switch-storage"
	}
	return destroyCurrentSwitchNode(node, state)
}
