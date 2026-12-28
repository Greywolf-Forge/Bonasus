// SPDX-License-Identifier: MIT
package nap

import "errors"

func currentLegacyExtraSourceVersion(version uint32) bool {
	return version == 0x04020100 || version == 0x04020200
}

type currentLegacyExtraFrame struct {
	cause              error
	list               *currentExtraList
	current, savedNext *CurrentExtraData
	phase              string
}

func (e *currentLegacyExtraFrame) Error() string {
	if e.cause == nil {
		return "SOURCE legacy ExtraData PostLink has not returned"
	}
	return e.cause.Error()
}
func (e *currentLegacyExtraFrame) Unwrap() error { return e.cause }

func (s *currentSourceStream) legacyExtraForRecord(record int32) (*CurrentExtraData, error) {
	if record == -1 {
		return nil, nil
	}
	if record < 0 || int(record) >= len(s.records) || s.records[record].extra == nil {
		return nil, unsupportedCurrent("SOURCE legacy ExtraData reference %d needs its actual physical pointer receiver", record)
	}
	e := s.records[record].extra
	if e.current == nil || e.current.terminal {
		return nil, unsupportedCurrent("SOURCE legacy ExtraData reference %d reached an unavailable receiver", record)
	}
	return e, nil
}

func (s *currentSourceStream) linkExtraRecord(record int) error {
	entry := &s.records[record]
	if entry.linked {
		return nil
	}
	e := entry.extra
	if e == nil || e.current == nil || e.current.terminal {
		return errors.New("SOURCE ExtraData Link lacks its actual physical receiver")
	}
	if s.version < 0x0500000b {
		if !currentLegacyExtraSourceVersion(s.version) || !entry.baseRead ||
			len(entry.extraRefs) != 1 || e.current.phase != "loaded" {
			return unsupportedCurrent("SOURCE legacy ExtraData Link lacks its completed exact Load")
		}
		next, err := s.legacyExtraForRecord(entry.extraRefs[0])
		if err != nil {
			return err
		}
		e.current.legacyNext, e.current.legacyNextMode = next, true
	}
	entry.linked = true
	return nil
}

func currentLegacyObjectNETPostLinkKind(kind string) bool {
	switch kind {
	case "NiNode", "NiSortAdjustNode", "NiBillboardNode", "NiTriShape", "NiTriStrips",
		"NiParticles", "NiAutoNormalParticles", "NiRotatingParticles", "NiParticleMeshes",
		"NiMaterialProperty", "NiAlphaProperty", "NiZBufferProperty",
		"NiVertexColorProperty", "NiTexturingProperty", "NiStencilProperty":
		return true
	}
	return false
}

func (s *currentSourceStream) postLinkObjectNETRecord(record int) error {
	if s.postLinkExtra != nil {
		return s.postLinkExtra
	}
	entry := &s.records[record]
	var list *currentExtraList
	if entry.av != nil {
		list = &entry.av.extras
	} else if entry.property != nil {
		list = &entry.property.extras
	}
	if list == nil || entry.objectNETPostLinked {
		return nil
	}
	if !s.linkComplete || !entry.linked || !list.linked || !list.physical {
		return errors.New("SOURCE ObjectNET PostLink precedes its completed physical Link")
	}
	if list.legacyHeadMode {
		if list.legacyHead != nil && !currentLegacyObjectNETPostLinkKind(entry.kind) {
			return unsupportedCurrent("SOURCE legacy ObjectNET PostLink dispatch for %s is not qualified", entry.kind)
		}
		if err := s.convertLegacyExtras(list); err != nil {
			return err
		}
	}

	for _, e := range list.slots {
		if e != nil && e.kind == "NiVertWeightsExtraData" {
			return unsupportedCurrent("SOURCE ObjectNET VertWeights removal requires its actual typed lifetime")
		}
	}
	entry.objectNETPostLinked = true
	return nil
}

func (s *currentSourceStream) abandonLegacyExtras(limit int) {
	for i := range s.records[:limit] {
		r := &s.records[i]
		var list *currentExtraList
		switch {
		case r.av != nil:
			list = &r.av.extras
		case r.property != nil:
			list = &r.property.extras
		case r.texture != nil:
			list = &r.texture.extras
		}
		if list != nil && list.legacyHeadMode {
			list.legacyHead, list.legacyHeadMode = nil, false
		}
		if r.extra != nil && r.extra.current != nil && r.extra.current.legacyNextMode {
			r.extra.current.legacyNext, r.extra.current.legacyNextMode = nil, false
		}
	}
}

func (s *currentSourceStream) convertLegacyExtras(list *currentExtraList) error {
	head := list.legacyHead
	if head == nil {
		list.legacyHeadMode = false
		return nil
	}
	frame := &currentLegacyExtraFrame{list: list, current: head, phase: "next-read"}
	s.postLinkExtra = frame

	list.legacyHead, list.legacyHeadMode, list.legacyConverting = nil, false, true
	for frame.current != nil {
		e := frame.current
		if e.current == nil || e.current.terminal {
			frame.cause = unsupportedCurrent("SOURCE legacy ExtraData PostLink reached an unavailable next receiver")
			return frame
		}
		if !e.current.legacyNextMode {

			frame.cause = unsupportedCurrent("SOURCE legacy ExtraData PostLink next is no longer a borrowed link")
			return frame
		}
		frame.savedNext = e.current.legacyNext

		e.current.legacyNext, e.current.legacyNextMode = nil, false
		e.current.rawName = nil
		e.name, e.value.Name = "", ""
		e.current.namePresent, e.current.namePending = false, false
		frame.phase = "add"
		if err := list.addPhysical(e); err != nil {
			frame.cause = err
			return frame
		}
		frame.current = frame.savedNext
		frame.phase = "next-read"
	}
	list.legacyConverting = false
	s.postLinkExtra = nil
	return nil
}
