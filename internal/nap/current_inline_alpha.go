// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

func isCurrentLegacyAlpha(r *NIFRecordRange) bool {
	return r.Type == "NiAlphaController" && r.Animation != nil && r.Animation.Version != 0 && r.Animation.Version < 0x0a010068
}

func bindCurrentLegacyAlpha(records []NIFRecordRange, owner, id int32) (inlineChannel, error) {
	ch := inlineChannel{controller: id, node: -1, property: owner}
	if id < 0 || int(id) >= len(records) || owner < 0 || int(owner) >= len(records) {
		return ch, errors.New("legacy Alpha owner/controller outside source")
	}
	r := &records[id]
	c := r.Clock
	if !isCurrentLegacyAlpha(r) || c == nil || c.Target != owner || c.Interpolator != -1 || c.Data < -1 || int(c.Data) >= len(records) {
		return ch, fmt.Errorf("invalid legacy Alpha #%d owner/input", id)
	}
	if records[owner].Type != "NiMaterialProperty" {
		return ch, unsupportedCurrent("legacy Alpha #%d requires its %s target operator", id, records[owner].Type)
	}
	if !finite32(c.Frequency) || !finite32(c.Phase) || !finite32(c.Start) || !finite32(c.Stop) {
		return ch, errors.New("nonfinite legacy Alpha clock")
	}
	loaded, err := currentControllerLoadFlags(r.Animation.Version, c.Flags, 0x80, c.Backwards)
	if err != nil {
		return ch, err
	}
	ch.clock = *c
	ch.clock.Flags, err = currentInterpControllerLoadFlags(r.Animation.Version, loaded.flags, c.ManagerControlledByte)
	if err != nil {
		return ch, err
	}
	var data *KFRecord
	if c.Data >= 0 {
		loaded := &records[c.Data]
		data = &KFRecord{Type: loaded.Type, Track: loaded.FloatData}
	}

	ch.floatInput, err = currentLegacyFloatInput(id, data)
	return ch, err
}
