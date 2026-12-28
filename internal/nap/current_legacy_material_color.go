// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
)

func loadCurrentMaterialColor(clock KFController, version uint32, selector uint16) (KFController, uint16, error) {
	loaded, err := currentControllerLoadFlags(version, clock.Flags, 0x80, clock.Backwards)
	if err != nil {
		return clock, selector, err
	}
	clock.Flags, err = currentInterpControllerLoadFlags(version, loaded.flags, clock.ManagerControlledByte)
	if err != nil {
		return clock, selector, err
	}
	if version < 0x0a000102 {
		selector = (loaded.legacyFlags >> 5) & 255
	}
	return clock, selector, nil
}

func currentLegacyMaterialColorInput(record int32, data *KFRecord) (*currentPoint3Source, error) {
	unset := [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	if data == nil {
		return prepareCurrentPoint3(record, unset, nil)
	}
	if data.Type != "NiPosData" || data.Track == nil {
		return nil, errors.New("legacy MaterialColor does not select physical PosData")
	}
	keys := data.Track
	if len(keys.Keys) == 0 {
		return prepareCurrentPoint3(record, unset, nil)
	}
	first := [3]float32{keys.Keys[0].Value[0], keys.Keys[0].Value[1], keys.Keys[0].Value[2]}
	constant := len(keys.Keys) == 1
	if len(keys.Keys) > 1 && (keys.Mode == 1 || keys.Mode == 5) {
		constant = true
		for _, key := range keys.Keys[1:] {
			if first != ([3]float32{key.Value[0], key.Value[1], key.Value[2]}) {
				constant = false
				break
			}
		}
	}
	if constant {
		return prepareCurrentPoint3(record, first, nil)
	}
	return prepareCurrentPoint3(record, unset, keys)
}

func isCurrentLegacyMaterialColor(r *NIFRecordRange) bool {
	return r.Type == "NiMaterialColorController" && r.Animation != nil && r.Animation.Version != 0 && r.Animation.Version < 0x0a010068
}

func bindCurrentLegacyMaterialColor(records []NIFRecordRange, owner, id int32) (inlineChannel, error) {
	ch := inlineChannel{controller: id, node: -1, property: owner, color: true}
	if id < 0 || int(id) >= len(records) || owner < 0 || int(owner) >= len(records) {
		return ch, errors.New("legacy MaterialColor owner/controller outside source")
	}
	r := &records[id]
	c := r.Clock
	if !isCurrentLegacyMaterialColor(r) || records[owner].Type != "NiMaterialProperty" || c == nil || c.Target != owner || c.Interpolator != -1 || c.Data < -1 || int(c.Data) >= len(records) {
		return ch, fmt.Errorf("invalid legacy MaterialColor #%d owner/input", id)
	}
	if !finite32(c.Frequency) || !finite32(c.Phase) || !finite32(c.Start) || !finite32(c.Stop) {
		return ch, errors.New("nonfinite legacy MaterialColor clock")
	}
	var err error
	ch.clock, ch.colorTarget, err = loadCurrentMaterialColor(*c, r.Animation.Version, r.ColorTarget)
	if err != nil {
		return ch, err
	}
	ch.colorTarget &= 7
	var data *KFRecord
	if c.Data >= 0 {
		loaded := &records[c.Data]
		data = &KFRecord{Type: loaded.Type, Track: loaded.Position}
	}
	ch.pointInput, err = currentLegacyMaterialColorInput(id, data)
	if err == nil {
		ch.posed = ch.pointInput.value
	}
	return ch, err
}
