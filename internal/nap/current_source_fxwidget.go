// SPDX-License-Identifier: MIT
package nap

import "fmt"

type currentRadioGroup struct{ peers []*plotCurrentAV }

func currentFxWidgetKind(kind string) bool {
	switch kind {
	case "FxWidget", "FxButton", "FxRadioButton":
		return true
	}
	return false
}

func currentNodeChildren(kind string) bool {
	return currentPlainNodeBody(kind) || currentFxWidgetKind(kind)
}

func (s *currentSourceStream) linkFxWidget(node *plotCurrentAV) error {
	data := node.record.FxWidget
	if data == nil {
		return unsupportedCurrent("SOURCE widget %d has no extension", node.record.Index)
	}
	if node.record.Type != "FxRadioButton" {
		return nil
	}
	if data.Radio == nil {
		return unsupportedCurrent("SOURCE radio %d has no group", node.record.Index)
	}
	peers := make([]*plotCurrentAV, len(data.Radio.Buttons))
	for j, ref := range data.Radio.Buttons {
		if ref == -1 {
			continue
		}
		if ref < 0 || int(ref) >= len(s.records) || s.records[ref].av == nil || !s.records[ref].avOwned {
			return fmt.Errorf("SOURCE radio %d peer %d has no AV at %d", node.record.Index, j, ref)
		}
		peers[j] = s.records[ref].av
	}
	node.effectLifetime.radioGroup = &currentRadioGroup{peers: peers}
	return nil
}

func cloneAVRecord(r *NIFRecordRange) *NIFRecordRange {
	if !currentFxWidgetKind(r.Type) {
		return r
	}
	out := *r
	out.Type = "NiNode"
	out.FxWidget = nil
	return &out
}
