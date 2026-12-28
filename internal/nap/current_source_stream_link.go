// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

func (i *CurrentImport) SourceTextureForRecord(record int) (CurrentSourceTextureReference, error) {
	if i == nil || i.sourceTextures == nil {
		return CurrentSourceTextureReference{}, unsupportedCurrent("CURRENT import has no live SOURCE texture Link")
	}
	t, found := i.sourceTextures[record]
	if !found {
		return CurrentSourceTextureReference{}, fmt.Errorf("SOURCE record %d is not a linked NiSourceTexture", record)
	}
	ref := CurrentSourceTextureReference{source: t}
	if t != nil {
		if _, err := ref.live(); err != nil {
			return CurrentSourceTextureReference{}, err
		}
	}
	return ref, nil
}

func (s *currentSourceStream) linkTextureProperty(i *CurrentImport, record int) error {
	p := s.records[record].texturing
	if p == nil || p.current == nil {
		return errors.New("SOURCE Map Link lacks its actual table receiver")
	}
	if s.records[record].linked {
		return nil
	}
	if err := s.linkObjectNETExtras(&p.current.extras, p.current.extraRefs); err != nil {
		return err
	}
	if err := s.linkPropertyController(p.current); err != nil {
		return err
	}
	p.current.baseLinked = true
	p.current.flags &^= 0x0ff0
	link := func(d *NIFTextureDescriptorRaw) error {
		if !d.Enabled {
			return nil
		}
		ref, err := s.textureForRecord(d.SourceTexture)
		if err != nil {
			return err
		}
		return d.SetCurrentSourceTexture(ref)
	}
	for n := range p.Textures {
		if err := link(&p.Textures[n]); err != nil {
			return err
		}
		if n >= 6 && p.Textures[n].Enabled {
			p.current.flags = (p.current.flags & 0xf00f) | ((p.current.flags + 0x10) & 0x0ff0)
		}
	}
	for n := range p.ShaderTextures {
		if err := link(&p.ShaderTextures[n].Texture); err != nil {
			return err
		}
	}
	s.records[record].linked = true
	return nil
}

func (s *currentSourceStream) linkTextureEffect(i *CurrentImport, record int) error {
	object, err := i.RecordObject(record)
	if err != nil {
		return err
	}
	n := i.tree.nodes[object]
	if n.texture == nil {
		return errors.New("SOURCE TextureEffect Link has no constructed receiver")
	}
	ref, err := s.textureForRecord(n.texture.textureRecord)
	if err != nil {
		return err
	}
	if err := n.texture.sourceTexture.Set(ref); err != nil {
		return err
	}
	n.texture.sourceTextureObserved = true
	return nil
}

type CurrentSourceRecordLinker interface {
	LinkSourceRecord(*CurrentImport, int) error
}

func (s *currentSourceStream) linkImport(i *CurrentImport, skins map[int]*currentSkinState) error {
	if err := s.linkRecords(i); err != nil {
		return err
	}
	return s.admitLegacyTransformChannels(i)
}

func (s *currentSourceStream) linkRecords(i *CurrentImport) error {
	if s.cameraLink != nil {
		return s.cameraLink
	}
	if s.legacyParticleCall != nil {
		return s.legacyParticleCall
	}
	if s.postLinkRuntime != nil {
		return s.postLinkRuntime
	}
	if s.postLinkExtra != nil {
		return s.postLinkExtra
	}
	if i == nil && !s.kfSource && !s.imageSource {
		return unsupportedCurrent("SOURCE Link has no actual AV, KF or NIF image caller")
	}
	if i != nil {
		if err := s.adoptTexturingBank(i); err != nil {
			return err
		}
	}
	for record := range s.records {
		if s.imageSource && !isCurrentNIFImageRecord(s.records[record].kind) {
			return unsupportedCurrent("SOURCE NIF image Link #%d requires an unqualified %s receiver", record, s.records[record].kind)
		}
		if err := s.linkRecord(record); err != nil {
			return fmt.Errorf("SOURCE Link #%d: %w", record, err)
		}
		if err := s.linkAnimationRecord(i, record); err != nil {
			return fmt.Errorf("SOURCE controller Link #%d: %w", record, err)
		}
		if err := s.linkSourceManager(record); err != nil {
			return fmt.Errorf("SOURCE Manager Link #%d: %w", record, err)
		}
		if err := s.linkSequenceRecord(record); err != nil {
			return fmt.Errorf("SOURCE sequence Link #%d: %w", record, err)
		}
		if i == nil {

			s.records[record].linked = true
			continue
		}
		if err := s.linkAVRecord(i, record); err != nil {
			return fmt.Errorf("SOURCE AV Link #%d: %w", record, err)
		}
		if err := s.linkGeometryRecord(i, record); err != nil {
			return fmt.Errorf("SOURCE Geometry Link #%d: %w", record, err)
		}
		if err := i.linkEffectExclusionsObjects(i.records[record]); err != nil {
			return err
		}
		if err := i.linkCurrentNodeEffectsRecord(record); err != nil {
			return err
		}
		if err := s.linkCurrentLODRecord(record); err != nil {
			return fmt.Errorf("SOURCE NiLOD Link #%d: %w", record, err)
		}
		switch s.records[record].kind {
		case "NiTextureEffect":
			if err := s.linkTextureEffect(i, record); err != nil {
				return fmt.Errorf("SOURCE effect Link #%d: %w", record, err)
			}
		case "NiTexturingProperty":
			if err := s.linkTextureProperty(i, record); err != nil {
				return fmt.Errorf("SOURCE Map Link #%d: %w", record, err)
			}
		}
		if err := s.linkSkinRecord(i, record); err != nil {
			return fmt.Errorf("SOURCE Skin Link #%d: %w", record, err)
		}
		if runtime, ok := i.runtime.(CurrentSourceRecordLinker); ok {
			if err := runtime.LinkSourceRecord(i, record); err != nil {
				return fmt.Errorf("SOURCE typed Link #%d: %w", record, err)
			}
		}
	}
	s.linkComplete = true

	for record := range s.records {
		if err := s.postLinkObjectNETRecord(record); err != nil {
			return fmt.Errorf("SOURCE ObjectNET PostLink #%d: %w", record, err)
		}
		if err := s.postLinkTextureRecord(record); err != nil {
			return fmt.Errorf("SOURCE texture PostLink #%d: %w", record, err)
		}
		if i != nil {
			if err := s.postLinkCurrentSwitchRecord(record); err != nil {
				return fmt.Errorf("SOURCE Switch PostLink #%d: %w", record, err)
			}
			if err := s.postLinkGeometryRecord(i, record); err != nil {
				return fmt.Errorf("SOURCE Geometry PostLink #%d: %w", record, err)
			}
		}
		if err := s.postLinkSkinRecord(record); err != nil {
			return fmt.Errorf("SOURCE Skin PostLink #%d: %w", record, err)
		}
		if err := s.postLinkAnimationRecord(i, record); err != nil {
			return fmt.Errorf("SOURCE PostLink #%d: %w", record, err)
		}
		if err := s.postLinkSourceManager(i, record); err != nil {
			return fmt.Errorf("SOURCE Manager PostLink #%d: %w", record, err)
		}
		if err := s.postLinkSequenceRecord(record); err != nil {
			return fmt.Errorf("SOURCE sequence PostLink #%d: %w", record, err)
		}
		if err := s.postLinkRuntimeRecord(i, record); err != nil {
			return fmt.Errorf("SOURCE typed PostLink #%d: %w", record, err)
		}
	}
	if i == nil {
		return nil
	}
	i.sourceTextures = make(map[int]*currentSourceTexture)
	for record, entry := range s.records {
		if entry.kind == "NiSourceTexture" {
			i.sourceTextures[record] = entry.texture
		}
	}
	return nil
}
