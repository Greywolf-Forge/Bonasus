// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
)

func uniqueControllerOwner(records []NIFRecordRange, id int32) int32 {
	seen := make(map[int32]bool)
	for id >= 0 && int(id) < len(records) && !seen[id] {
		seen[id] = true
		parent := int32(-1)
		head := false
		for i, r := range records {
			for _, ref := range r.References {
				if ref.Value != id || ref.Role != "next" && ref.Role != "controller" {
					continue
				}
				if parent >= 0 {
					return -1
				}
				parent, head = int32(i), ref.Role == "controller"
			}
		}
		if head {
			return parent
		}
		if parent < 0 || currentControllerClock(&records[parent]) == nil {
			return -1
		}
		id = parent
	}
	return -1
}

func (s *currentSourceStream) extendTextureTargets(path string, records []NIFRecordRange, report func(string)) error {
	for id := range records {
		r := &records[id]
		motion := r.TextureMotion
		if r.Type != "NiTextureTransformController" || r.Clock == nil || motion == nil ||
			motion.Target < 0 || int(motion.Target) >= len(records) || motion.Target != r.Clock.Target ||
			records[motion.Target].Type == "NiTexturingProperty" || recordLink(*r, "target") != motion.Target ||
			motion.Slot > math.MaxUint16 || motion.Member > 4 {
			continue
		}
		target := &s.records[motion.Target]
		if target.av == nil && target.property == nil {
			continue
		}
		owner := uniqueControllerOwner(records, int32(id))
		if owner < 0 || records[owner].Type != "NiTexturingProperty" {
			continue
		}
		texture := s.records[owner].texturing
		c := s.records[id].controller
		if texture == nil || texture.current == nil || texture.current.terminal ||
			c == nil || !c.loaded || c.linked || c.clock.Target != motion.Target || c.texture == nil ||
			c.texture.slot != uint16(motion.Slot) || c.texture.shader != motion.ShaderMap || c.texture.operation != motion.Member {
			return errors.New("texture controller extension lost the physical Load receivers")
		}
		descriptor, err := currentTextureDescriptor(texture, c.texture.shader, c.texture.slot)
		if err != nil || descriptor == nil {
			continue
		}
		effective := *motion
		effective.Target = owner
		r.TextureMotion, r.Clock = &effective, &effective.KFController
		c.clock.Target = owner
		report(fmt.Sprintf("Bonasus extension resolved %q %s #%d target #%d %s to its owning NiTexturingProperty #%d (shader=%t slot=%d)",
			path, r.Type, id, motion.Target, records[motion.Target].Type, owner, motion.ShaderMap, motion.Slot))
	}
	return nil
}
