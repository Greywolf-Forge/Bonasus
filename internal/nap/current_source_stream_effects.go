// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

func (s *currentSourceStream) constructAVRecord(record int, node *plotCurrentAV) error {
	if s == nil || record < 0 || record >= len(s.records) || node == nil {
		return errors.New("SOURCE AV factory has no physical table slot")
	}
	entry := &s.records[record]
	if entry.av != nil || entry.avOwned || node.origin != nil || len(node.children) != 0 {
		return errors.New("SOURCE AV factory attempted to readmit an existing object")
	}
	if node.record == nil {
		node.record = &NIFRecordRange{Type: entry.kind}
	}
	if node.record.Type != entry.kind {
		return errors.New("SOURCE AV factory type differs from its table record")
	}
	if currentNodeChildren(entry.kind) || entry.kind == "NiBillboardNode" || entry.kind == "NiSwitchNode" || entry.kind == "NiLODNode" {
		if err := initializeCurrentNodeConstructor(node, s.issuer, 0); err != nil {
			return err
		}
	} else {
		initializeCurrentAVLifetime(node)
		node.nameOwner = currentNameOwner{manager: s.issuer.currentNames()}
		node.unitProperties = &currentUnitProperties{physical: true}
		node.extras = currentExtraList{physical: true}
	}
	life := node.effectLifetime
	if life.references != 0 || life.terminal || life.retired {
		return errors.New("SOURCE AV factory did not return its literal constructor zero")
	}
	if node.particle() {
		if err := initializeCurrentParticleSystem(node); err != nil {
			return err
		}
		node.geometry.issuer, node.geometry.assets = s.issuer, s.assets
	}
	if isShaderGeometry(node.record) || node.legacyParticle() {
		if err := initializeCurrentGeometryLifetime(node); err != nil {
			return err
		}
		node.geometry.issuer, node.geometry.assets = s.issuer, s.assets
	}
	if node.record.Type == "NiParticleMeshes" {
		node.legacyMeshC4 = 1
	}
	life.sourceBaseDeferred = true

	if err := retainCurrentAV(node); err != nil {
		return err
	}
	entry.av = node
	if err := retainCurrentAV(node); err != nil {
		return err
	}
	entry.avOwned = true
	return releaseCurrentAV(node)
}

func (s *currentSourceStream) cleanupAVRecord(record int) error {
	if s == nil || record < 0 || record >= len(s.records) {
		return errors.New("SOURCE AV cleanup has no physical record slot")
	}
	entry := &s.records[record]
	if entry.av == nil {
		if entry.avOwned {
			return errors.New("SOURCE AV table owner lost its actual pointer")
		}
		return nil
	}
	if !entry.avOwned {
		return unsupportedCurrent("SOURCE AV table reached an incomplete owning store")
	}

	if err := releaseCurrentAV(entry.av); err != nil {
		return err
	}
	entry.av, entry.avOwned = nil, false
	return nil
}

func (s *currentSourceStream) loadSourceRootAt(index int, record int32) error {
	if s == nil || s.avRootsRead || index != s.avRootLoad || index < 0 || index >= math.MaxUint16 {
		return errors.New("SOURCE footer write is outside its reached WORD array")
	}
	ref, err := s.sourceRootReference(index, record)
	if err != nil {
		return err
	}

	if err := ref.retain(); err != nil {
		return err
	}

	s.avRoots = append(s.avRoots, currentSourceRootSlot{})
	if err := s.avRoots[index].Set(ref); err != nil {
		return err
	}
	if err := ref.release(); err != nil {
		return err
	}
	s.avRootLoad++
	return nil
}

func (s *currentSourceStream) loadSourceRoots(walk NIFRecordWalk) error {
	if s == nil {
		return errors.New("SOURCE footer has no physical stream")
	}
	if s.avRootsRead {
		return nil
	}
	for s.avRootLoad < len(walk.Roots) {
		index := s.avRootLoad
		if err := s.loadSourceRootAt(index, walk.Roots[index].Value); err != nil {
			return err
		}
	}
	s.avRootsRead = true
	return nil
}

func (s *currentSourceStream) linkAVRecord(i *CurrentImport, record int) error {
	if s == nil || record < 0 || record >= len(s.records) {
		return errors.New("SOURCE AV Link has no physical table slot")
	}
	if s.cameraLink != nil {
		return s.cameraLink
	}
	entry := &s.records[record]
	if entry.av == nil {
		return nil
	}
	if i == nil || i.tree == nil || entry.av.origin != i || !entry.avOwned {
		return errors.New("SOURCE AV Link lost its constructed namespace or table owner")
	}
	if entry.linked {
		return nil
	}
	node := entry.av

	node.effectLifetime.sourceBaseDeferred = false
	object, err := i.RecordObject(record)
	if err != nil || i.tree.nodes[object] != node {
		return errors.New("SOURCE AV Link did not resolve its actual table receiver")
	}
	var extraRefs []int32
	for _, field := range node.record.References {
		if strings.HasPrefix(field.Role, "extra[") || field.Role == "extra-next" {
			extraRefs = append(extraRefs, field.Value)
		}
	}
	for _, ref := range extraRefs {
		if ref >= 0 && int(ref) < len(s.records) && s.records[ref].extra != nil {
			s.records[ref].extra.source = i.rig
		}
	}
	if err := s.linkObjectNETExtras(&node.extras, extraRefs); err != nil {
		return err
	}
	if err := s.linkAVController(node); err != nil {
		return err
	}
	if err := s.linkAVProperties(i, record, node); err != nil {
		return err
	}

	if err := s.linkAVCollision(node); err != nil {
		return err
	}
	if node.record.Type == "NiCamera" {
		if err := s.linkCameraRecord(record); err != nil {
			return err
		}
	}
	if i.tree.IsNode(object) {
		if len(node.children) != 0 {
			return errors.New("SOURCE Node child slots were written before its Link")
		}
		count := 0
		for _, field := range node.record.References {
			if strings.HasPrefix(field.Role, "child[") {
				count++
			}
		}

		if count != 0 {
			if err := reserveCurrentAVChildren(node, count); err != nil {
				return err
			}
		}
		slot := 0
		for _, field := range node.record.References {
			if !strings.HasPrefix(field.Role, "child[") {
				continue
			}
			var ref CurrentAVReference
			if field.Value != -1 {
				if field.Value < 0 || int(field.Value) >= len(s.records) || s.records[field.Value].av == nil {
					return fmt.Errorf("SOURCE Node child slot %d has no physical AV", slot)
				}
				ref.node = s.records[field.Value].av
			}
			old, err := i.tree.setCurrentAVChildAt(object, slot, ref)
			if err != nil {
				return err
			}
			if !old.IsNull() {
				if err := old.Release(); err != nil {
					return err
				}
			}
			slot++
		}
	}
	if currentFxWidgetKind(entry.kind) {
		if err := s.linkFxWidget(node); err != nil {
			return err
		}
	}
	entry.linked = true
	return nil
}

func (i *CurrentImport) RootReference() (CurrentAVReference, error) {
	if i == nil || i.tree == nil {
		return CurrentAVReference{}, errors.New("CURRENT import has no root")
	}
	return i.tree.AVReference(i.root)
}

func (i *CurrentImport) ReleaseRoot() error {
	if i == nil || i.sourceRoot == nil {
		return unsupportedCurrent("CURRENT import has no acquired physical root owner")
	}
	return i.sourceRoot.Clear()
}

func (s *currentSourceStream) retainSourceLocal(i *CurrentImport) error {
	ref, err := i.RootReference()
	if err != nil {
		return err
	}
	found := false
	for slot := range s.avRoots {
		if s.avRoots[slot].Borrow() == ref {
			found = true
			break
		}
	}
	if !found {
		return errors.New("SOURCE caller selected a root outside the actual footer array")
	}

	if previous := s.avCallerTemp.Borrow(); !previous.IsNull() && previous != ref {
		return errors.New("SOURCE caller changed its pending root selection")
	}
	return s.avCallerTemp.Set(ref)
}

func (s *currentSourceStream) retainSourceOutput(i *CurrentImport) error {
	ref := s.avCallerTemp.Borrow()
	selected, err := i.RootReference()
	if err != nil {
		return err
	}
	if ref.IsNull() || ref != selected {
		return errors.New("SOURCE caller output lost its actual local selection")
	}
	if i.sourceRoot == nil {
		i.sourceRoot = new(CurrentAVSlot)
	}
	return i.sourceRoot.Set(ref)
}

func (s *currentSourceStream) cleanupSourceRoots() error {
	if s != nil && s.collisionVolumeLoad != nil {
		return s.collisionVolumeLoad
	}
	if s != nil && s.postLinkExtra != nil {
		return s.postLinkExtra
	}
	if s == nil {
		return nil
	}

	if !s.kfAfterFooter {
		if err := s.kfCallerTemp.Clear(); err != nil {
			return err
		}
	}
	if s.imageSource {

		if err := s.clearSourceFooter(); err != nil {
			return err
		}
	} else if err := s.destroySourceStream(); err != nil {
		return err
	}
	if s.kfAfterFooter {
		if err := s.kfCallerTemp.Clear(); err != nil {
			return err
		}
	}
	return s.avCallerTemp.Clear()
}

func (s *currentSourceStream) clearSourceFooter() error {
	if s == nil {
		return nil
	}
	for slot := range s.avRoots {
		if err := s.avRoots[slot].Clear(); err != nil {
			return err
		}
	}
	s.avRoots = s.avRoots[:0]
	return nil
}
