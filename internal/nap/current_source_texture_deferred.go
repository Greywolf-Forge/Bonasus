// SPDX-License-Identifier: MIT
package nap

type sourceFilePreload uint8

const (
	sourceFileNotFound sourceFilePreload = iota + 1
	sourceFileInactive
)

func (r CurrentSourceTextureReference) InactiveFilePreload() bool {
	return r.source != nil && r.source.filePreload == sourceFileInactive
}

func (s *currentSourceStream) preloadMissingFile(ref CurrentSourceTextureReference) error {
	t := ref.source
	property, inactive := s.inactiveFileSource(t)
	if inactive {
		t.filePreload = sourceFileInactive
	}
	accepted, err := ref.Preload()
	t.filePreload = 0
	if err == nil && !accepted && t.resident == nil && property != nil {
		reference := s.issuer.sourceFileReference(nil)
		t.deferredReference = &reference
		property.deferredFiles = true
	}
	return err
}

func (s *currentSourceStream) streamOwners(ref currentSourceRootReference) uint32 {
	owners := uint32(1)
	for i := 1; i < len(s.avRoots); i++ {
		if s.avRoots[i].value == ref {
			owners++
		}
	}
	return owners
}

func (s *currentSourceStream) inactiveFileSource(t *currentSourceTexture) (*currentPropertyLifetime, bool) {
	if !s.linkComplete || s.kfSource || s.imageSource || !t.static || t.direct ||
		t.resident != nil || t.pixels != nil || !t.filenameSet || t.filename == "" {
		return nil, false
	}
	owners := s.streamOwners(currentSourceRootReference{texture: t})
	if t.references == owners {
		return nil, true
	}
	if t.references != owners+1 {
		return nil, false
	}
	p, slot := s.normalMapProperty(t)
	if p == nil {
		return nil, false
	}
	owners = s.streamOwners(currentSourceRootReference{property: p})
	if p.references == owners {
		return nil, true
	}
	if p.references != owners+1 {
		return nil, false
	}
	awaitingPlayer := s.modelUse.playerMaps() && flagPlayerMap(p.texturing, slot)
	if s.modelUse == unitModel && slot == 0 {
		awaitingPlayer, _ = unitPlayerLayout(p.texturing)
	}
	for i := range s.records {
		n := s.records[i].av
		if n == nil || n.geometry == nil || n.unitProperties == nil {
			continue
		}
		if n.flags&1 == 0 {

			if awaitingPlayer && !n.effectSnapshot {
				_, first, err := n.unitProperties.first("NiTexturingProperty")
				if err == nil && first.physicalProperty() == p {
					return p, true
				}
			}
			continue
		}
		for _, cell := range n.unitProperties.local {
			if cell.physicalProperty() == p {
				return p, true
			}
		}
	}
	return nil, false
}

func (s *currentSourceStream) normalMapProperty(t *currentSourceTexture) (*currentPropertyLifetime, int) {
	for i := range s.records {
		p := s.records[i].texturing
		if p == nil || p.current == nil {
			continue
		}
		for j := range p.Textures {
			m := &p.Textures[j]
			if m.Enabled && m.currentSource != nil && m.currentSource.Borrow().source == t {
				return p.current, j
			}
		}
	}
	return nil, -1
}

func (d *NIFTextureDescriptorRaw) markDeferredFile() {
	if d.currentMap == nil || d.currentMap.property == nil || d.currentSource == nil {
		return
	}
	if t := d.currentSource.Borrow().source; t != nil && t.deferredReference != nil {
		d.currentMap.property.deferredFiles = true
	}
}

func (n *plotCurrentAV) prepareDeferredFiles() error {
	state := n.unitProperties
	if n.effectSnapshot || n.geometry == nil || state == nil || !state.physical || !state.prepared || state.retired {
		return nil
	}
	p := state.reached(unitTexturing).physicalProperty()
	if p == nil || !p.deferredFiles {
		return nil
	}
	if p.terminal || p.retired || p.texturing == nil || p.normalFreed || p.pendingMap != nil || p.mapReplacement != nil {
		return unsupportedCurrent("deferred texture preparation requires its live TexturingProperty")
	}
	for i := range p.texturing.Textures {
		if err := p.texturing.Textures[i].prepareDeferredFile(); err != nil {
			return err
		}
	}
	for i := range p.texturing.ShaderTextures {
		if err := p.texturing.ShaderTextures[i].Texture.prepareDeferredFile(); err != nil {
			return err
		}
	}
	p.deferredFiles = false
	return nil
}

func (d *NIFTextureDescriptorRaw) prepareDeferredFile() error {
	if !d.Enabled || d.currentSource == nil || d.sourceObserved {
		return nil
	}
	t := d.currentSource.Borrow().source
	if t == nil || t.deferredReference == nil {
		return nil
	}
	if t.resident == nil {
		accepted, err := (CurrentSourceTextureReference{source: t}).Preload()
		if err != nil {
			return err
		}
		if !accepted || t.resident == nil {
			return unsupportedCurrent("deferred texture %q has no renderer allocation", t.filename)
		}
	}
	if !t.resident.SourceTextureReady() {
		return unsupportedCurrent("deferred texture %q is not ready", t.filename)
	}
	t.deferredReference = nil
	return nil
}
