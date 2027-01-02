// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"strings"
)

func directAlphaMaterial(records []NIFRecordRange, id int) (int32, bool) {
	r := &records[id]
	if r.Type != "NiAlphaController" || r.Clock == nil {
		return -1, false
	}
	c := r.Clock
	if c.Target < 0 || int(c.Target) >= len(records) || c.Interpolator < 0 || int(c.Interpolator) >= len(records) ||
		records[c.Interpolator].Type != "NiFloatInterpolator" || recordLink(*r, "target") != c.Target ||
		recordLink(*r, "interpolator") != c.Interpolator {
		return -1, false
	}
	mesh := records[c.Target]
	if mesh.Type != "NiTriShape" && mesh.Type != "NiTriStrips" {
		return -1, false
	}
	material := int32(-1)
	for _, ref := range mesh.References {
		if !strings.HasPrefix(ref.Role, "property[") || ref.Value < 0 {
			continue
		}
		if int(ref.Value) >= len(records) {
			return -1, false
		}
		if records[ref.Value].Type == "NiMaterialProperty" {
			if material >= 0 {
				return -1, false
			}
			material = ref.Value
		}
	}
	if material < 0 || recordLink(records[material], "controller") != int32(id) {
		return -1, false
	}
	for i, rec := range records {
		for _, ref := range rec.References {
			if ref.Value == int32(id) && (ref.Role == "next" || ref.Role == "controller" && int32(i) != material) {
				return -1, false
			}
			if ref.Value == material && strings.HasPrefix(ref.Role, "property[") && int32(i) != c.Target {
				return -1, false
			}
		}
	}
	return material, true
}

func (s *currentSourceStream) extendAlphaTargets(path string, records []NIFRecordRange, report func(string)) error {
	for id := range records {
		material, ok := directAlphaMaterial(records, id)
		if !ok {
			continue
		}
		wire := records[id].Clock
		ctrl := s.records[id].controller
		prop := s.records[material].property
		if ctrl == nil || !ctrl.loaded || ctrl.linked || ctrl.clock.Target != wire.Target || ctrl.clock.Interpolator != wire.Interpolator ||
			prop == nil || prop.material == nil || prop.terminal || s.records[wire.Target].av == nil {
			return errors.New("alpha material extension lost the physical Load receivers")
		}
		effective := *wire
		effective.Target = material
		records[id].Clock = &effective
		ctrl.clock.Target = material
		report(fmt.Sprintf("Bonasus extension resolved %q NiAlphaController #%d target #%d %s to its owning NiMaterialProperty #%d", path, id, wire.Target, records[wire.Target].Type, material))
	}
	return nil
}
