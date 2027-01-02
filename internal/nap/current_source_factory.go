// SPDX-License-Identifier: MIT
package nap

import "fmt"

func (s *currentSourceStream) constructRecords(header NIFContainerHeader) (map[int]*plotCurrentAV, map[int]*currentSkinState, error) {
	constructed := make(map[int]*plotCurrentAV)
	constructedSkins := make(map[int]*currentSkinState)
	step := func(record int, kind string) error {
		if err := s.constructRecord(record, kind, constructed, constructedSkins); err != nil {
			return err
		}
		if s.kfSource && !s.records[record].hasFactoryObject() {
			return unsupportedCurrent("SOURCE KF factory %s has no qualified physical receiver", kind)
		}
		return nil
	}
	if s.inline {
		s.inlineFactory = step
		return constructed, constructedSkins, nil
	}
	for record, index := range header.RecordTypeIndices {
		if int(index) >= len(header.RecordTypeTable) {
			return nil, nil, fmt.Errorf("SOURCE factory #%d has an invalid type index", record)
		}
		if err := step(record, header.RecordTypeTable[index]); err != nil {
			return nil, nil, fmt.Errorf("SOURCE factory #%d: %w", record, err)
		}
	}
	return constructed, constructedSkins, nil
}

func (s *currentSourceStream) constructRecord(record int, typeName string, constructed map[int]*plotCurrentAV, constructedSkins map[int]*currentSkinState) error {
	if err := s.construct(record, typeName); err != nil {
		return err
	}
	if kind, effect := dynamicEffectKind(typeName); effect {
		node, err := s.issuer.constructAV(kind)
		if err != nil {
			return err
		}
		constructed[record] = node
		return s.constructAVRecord(record, node)
	}
	if currentLegacyParticleAVKind(typeName) && !currentLegacyParticleVersion(s.version) {
		return unsupportedCurrent("SOURCE old Particle AV version %#x is not qualified", s.version)
	}
	switch typeName {
	case "NiSkinInstance":
		constructedSkins[record] = s.records[record].skin
	case "NiNode", "FxWidget", "FxButton", "FxRadioButton", "NiSortAdjustNode", "NiBillboardNode", "NiSwitchNode", "NiLODNode", "NiTriShape", "NiTriStrips", "NiParticleSystem", "NiMeshParticleSystem", "NiParticles", "NiAutoNormalParticles", "NiRotatingParticles", "NiParticleMeshes":
		constructed[record] = newCurrentAV(s.issuer.ConstructionProfile())
		switch typeName {
		case "NiBillboardNode":
			constructed[record].initCurrentBillboard()
		case "NiSwitchNode":
			constructed[record].initCurrentSwitch()
		case "NiLODNode":
			constructed[record].initCurrentLOD()
		}
		if err := s.constructAVRecord(record, constructed[record]); err != nil {
			return err
		}
		if typeName == "NiTriShape" || typeName == "NiTriStrips" || currentLegacyParticleAVKind(typeName) {
			constructed[record].skinSlot = &currentGeometrySkinSlot{constructed: 1}
		}
	case "NiCamera":
		node := newCurrentAV(s.issuer.ConstructionProfile())
		node.initCurrentCamera()
		constructed[record] = node
		return s.constructAVRecord(record, node)
	}
	return nil
}

func (r *currentSourceRecord) hasFactoryObject() bool {
	return r.av != nil || r.skin != nil || r.skinData != nil || r.skinPartition != nil ||
		r.legacyModifier != nil || !r.particleModifier.IsNull() || !r.particleCollider.IsNull() || !r.particleData.IsNull() || r.geometryData != nil || r.rangeLOD != nil ||
		r.collision != nil || r.scalar != nil || r.blend != nil || r.keyData != nil || r.controller != nil || r.interpolator != nil ||
		r.point3 != nil || r.uvData != nil || r.transformData != nil || r.morphData != nil ||
		r.compactData != nil || r.compactBasis != nil || r.sequence != nil ||
		r.stringPalette != nil || r.avPalette != nil || r.texture != nil ||
		r.pixels != nil || r.extra != nil || r.palette != nil || r.property != nil || r.legacyEmitterData != nil
}

func (s *currentSourceStream) constructInlineRecord(record int, cursor *nifPayload) (string, error) {
	if !s.inline || s.closed || s.inlineFactory == nil ||
		record != s.inlineHighWater || record < 0 || record >= len(s.records) {
		return "", fmt.Errorf("SOURCE inline factory is outside its reached table prefix")
	}
	n, err := cursor.u32()
	if err != nil {
		return "", err
	}
	if n > 255 {
		return "", unsupportedCurrent("SOURCE inline type length %d exceeds its qualified 256-byte caller buffer", n)
	}
	reader := nifRecordReader{cursor: cursor, sourceStream: s, sourceRecord: record}
	f := nifFields{r: &reader}
	raw := f.sourceBytes(uint64(n), func([]byte) error { return nil })
	if f.err != nil {
		return "", f.err
	}
	kind := sourceCString(string(raw))
	err = s.inlineFactory(record, kind)
	allocated := s.records[record].hasFactoryObject()
	if allocated {
		s.inlineHighWater = record + 1
	}
	if err != nil {
		return kind, fmt.Errorf("SOURCE inline factory #%d: %w", record, err)
	}
	if !allocated {

		return kind, unsupportedCurrent("SOURCE inline factory %q has no qualified physical receiver", kind)
	}
	return kind, nil
}
