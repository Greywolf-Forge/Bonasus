// SPDX-License-Identifier: MIT
package nap

import "slices"

func (p *CurrentPixelData) MatchesSourceTextureUpload(identity *CurrentPixelData, revision uint64, palette *CurrentPixelPaletteObservation) (bool, error) {
	if err := p.valid(); err != nil {
		return false, err
	}
	if p != identity || p.uploadRevision != revision {
		return false, nil
	}
	if p.palette == nil {
		return palette == nil, nil
	}
	if err := p.palette.valid(); err != nil {
		return false, err
	}
	if palette == nil || palette.identity != p.palette || palette.revision != p.palette.revision {
		return false, nil
	}

	return uint64(p.palette.count) == uint64(len(palette.value.Entries)) &&
		p.palette.value.HasAlpha == palette.value.HasAlpha &&
		slices.Equal(p.palette.value.Entries, palette.value.Entries), nil
}

type CurrentDrawTextureReceiver interface {
	PrepareCurrentDrawSourceTexture(CurrentSourceTextureReference) (bool, error)
}

func (r CurrentSourceTextureReference) SynchronizeCurrentSourceTexturePublication() error {
	return r.synchronizeCurrentSourceTexturePublication(nil)
}

func (r CurrentSourceTextureReference) synchronizeCurrentSourceTexturePublication(receiver CurrentDrawTextureReceiver) error {
	t, err := r.live()
	if err != nil {
		return err
	}
	if t.pixels == nil || t.resident == nil || !t.resident.SourceTextureReady() {
		return nil
	}
	state, ok := t.resident.(interface {
		SourceTexturePixelsCurrent(*CurrentPixelData) (bool, error)
	})
	if !ok {
		return unsupportedCurrent("source publication lacks its resident upload metadata")
	}
	if t.uninstalledResident == nil {
		current, err := state.SourceTexturePixelsCurrent(t.pixels)
		if err != nil || current {
			return err
		}
	}
	if receiver == nil {
		if t.owner == nil || t.owner.geometry == nil {
			return unsupportedCurrent("source publication has no current renderer transport")
		}
		receiver, ok = t.owner.geometry.(CurrentDrawTextureReceiver)
		if !ok {
			return unsupportedCurrent("source publication lacks ordered live DRAW preparation")
		}
	}
	accepted, err := receiver.PrepareCurrentDrawSourceTexture(r)
	if err != nil {
		return err
	}
	if !accepted {
		return unsupportedCurrent("source publication live upload was not accepted")
	}
	return nil
}

func (s *CurrentTree) PrepareCurrentBaseTexturePublication(object int) {
	s.prepareCurrentTexturePublication(object, nil, 0)
}

func (s *CurrentTree) prepareUnitMaps(object int, receiver CurrentDrawTextureReceiver) error {
	return s.prepareCurrentTexturePublication(object, receiver, 0, 2, 6, 3, 4)
}

func (s *CurrentTree) PrepareCurrentUnitTexturePublication(object int) {
	s.prepareUnitMaps(object, nil)
}

func (s *CurrentTree) PrepareCurrentPrivateTexturePublication(object int, receiver CurrentDrawTextureReceiver) error {
	if receiver == nil {
		return unsupportedCurrent("private texture publication requires its DRAW receiver")
	}
	return s.prepareUnitMaps(object, receiver)
}

func (s *CurrentTree) prepareCurrentTexturePublication(object int, receiver CurrentDrawTextureReceiver, slots ...int) error {
	if s == nil || !s.valid(object) {
		return nil
	}
	node := s.nodes[object]
	if node.effectSnapshot || node.replaced || node.geometry == nil || node.effectLifetime == nil ||
		node.effectLifetime.terminal || node.effectLifetime.retired {
		return nil
	}
	state := node.unitProperties
	if state == nil || !state.physical || !state.prepared || state.retired ||
		state.mutation != nil || state.copyPending != nil || state.shadowPending != nil {
		return nil
	}
	property := state.reached(unitTexturing).physicalProperty()
	if property == nil || property.terminal || property.retired || property.texturing == nil ||
		property.mapReplacement != nil || property.pendingMap != nil {
		return nil
	}
	texturing := property.texturing
	if texturing.current != property || property.normalFreed {
		return nil
	}
	for _, slot := range slots {
		if slot < int(property.normalHighWater) && slot < int(property.normalCapacity) && slot < len(texturing.Textures) {
			err := texturing.Textures[slot].prepareCurrentTexturePublication(property, slot, receiver)
			if receiver != nil && err != nil {
				return err
			}
		}
	}
	return nil
}

func (mapping *NIFTextureDescriptorRaw) prepareCurrentTexturePublication(property *currentPropertyLifetime, slot int, receiver CurrentDrawTextureReceiver) error {
	m := mapping.currentMap
	if m == nil || m.terminal || m.retired || m.incomingFor != nil || m.property != property ||
		m.propertySlot != slot || m.shaderSlot || m.kind != 0 || !mapping.Enabled ||
		mapping.sourceObserved || mapping.currentSource == nil {
		return nil
	}
	texture := mapping.currentSource.Borrow()
	if texture.IsNull() {
		mapping.sourcePublicationErr = nil
		return nil
	}

	if texture.rendered != nil || texture.direct != nil {
		return nil
	}
	source := CurrentSourceTextureReference{source: texture.source}
	if err := source.synchronizeCurrentSourceTexturePublication(receiver); err != nil {
		mapping.sourcePublicationErr = err
		return err
	}

	resident, err := source.Resident()
	if err != nil {
		mapping.sourcePublicationErr = err
	} else if resident != nil && resident.SourceTextureReady() {
		mapping.sourcePublicationErr = nil
	}
	return mapping.sourcePublicationErr
}
