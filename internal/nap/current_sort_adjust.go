// SPDX-License-Identifier: MIT
package nap

const currentSortObjectOff uint16 = 0x40

func currentPlainNodeBody(kind string) bool {
	return kind == "NiNode" || kind == "NiSortAdjustNode"
}

func (r *nifRecordReader) readCurrentSortAdjustNode() error {
	if err := r.readNiNode(); err != nil {
		return err
	}
	word, err := r.cursor.u32()
	if err != nil {
		return err
	}
	if int32(word) >= 2 {
		word = 0
	}
	mode := int32(word)
	r.sortMode = &mode
	if s := r.sourceStream; s != nil {
		n := s.records[r.sourceRecord].av
		if n == nil || n.record == nil || n.record.Type != "NiSortAdjustNode" {
			return unsupportedCurrent("SOURCE SortAdjustNode Load has no actual factory receiver")
		}
		n.sortMode = mode
	}
	if r.version < 0x14000004 {
		return r.readRef("sort-accumulator")
	}
	return nil
}

func (p *CurrentCullPass) sortAdjust(s *CurrentTree, n *plotCurrentAV, model func(int, float32, bool) error) error {
	begin := len(p.rows)
	if err := p.node(s, n, model); err != nil {
		return err
	}
	for _, row := range p.rows[begin:] {
		if n.sortMode == 1 {
			row.node.flags |= currentSortObjectOff
		} else {
			row.node.flags &^= currentSortObjectOff
		}
	}
	return nil
}
