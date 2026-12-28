// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

func (s *CurrentTree) CurrentNodeEffects(object int) ([]int, error) {
	links, err := s.currentNodeEffects(object)
	if err != nil {
		return nil, err
	}
	if len(s.nodes[object].capturedLights) != 0 {
		return nil, unsupportedCurrent("CURRENT Node has captured physical lights; use CurrentCapturedLights")
	}
	var result []int
	for _, ref := range links {
		local := s.localEffectObject(ref)
		if local < 0 {
			return nil, unsupportedCurrent("CURRENT Node has a foreign effect; use typed effect references or observations")
		}
		result = append(result, local)
	}
	return result, nil
}

func (s *CurrentTree) currentNodeEffects(object int) ([]CurrentEffectReference, error) {
	header, err := s.currentNodeEffectHeader(object)
	if err != nil {
		return nil, err
	}
	return header.references(), nil
}

func (s *CurrentTree) currentNodeEffectHeader(object int) (*currentEffectLinkList, error) {
	if s == nil || !s.valid(object) || !s.IsNode(object) || s.nodes[object].replaced {
		return nil, errors.New("invalid CURRENT effect-list owner")
	}
	node := s.nodes[object]
	if !node.effectLinksObserved {
		return nil, unsupportedCurrent("CURRENT node %d has no reached effect Link operation", object)
	}
	return currentNodeEffectsHeader(node)
}

func (s *CurrentTree) AttachEffect(node, effect int) error {
	if _, err := s.currentNodeEffectHeader(node); err != nil {
		return err
	}
	if _, err := s.EffectKind(effect); err != nil {
		return err
	}
	if len(s.nodes[node].capturedLights) != 0 {
		return unsupportedCurrent("CURRENT mixed captured/live Node effect list is unqualified")
	}
	return attachCurrentEffect(s.nodes[node], CurrentEffectReference{node: s.nodes[effect]})
}

func (s *CurrentTree) AttachEffectReference(node int, ref CurrentEffectReference) error {
	if _, err := s.currentNodeEffectHeader(node); err != nil {
		return err
	}
	if _, _, err := ref.Resolve(); err != nil {
		return err
	}
	if s.nodes[node].effectSnapshot {
		return unsupportedCurrent("CURRENT snapshot receiver cannot attach a live effect")
	}
	if len(s.nodes[node].capturedLights) != 0 {
		return unsupportedCurrent("CURRENT mixed captured/live Node effect list is unqualified")
	}
	identity := ref.node.effectIdentity
	if s.effects != nil && s.effects != identity.issuer {
		return errors.New("CURRENT effect attachment mixes process owners")
	}
	s.effects = identity.issuer
	return attachCurrentEffect(s.nodes[node], ref)
}

func attachCurrentEffect(node *plotCurrentAV, ref CurrentEffectReference) error {
	header, err := currentNodeEffectsHeader(node)
	if err != nil {
		return err
	}
	if header.find(ref) != nil {
		return nil
	}
	prependCurrentNodeEffect(node, ref)
	return attachCurrentEffectTarget(ref, node)
}

func attachCurrentEffectTarget(ref CurrentEffectReference, node *plotCurrentAV) error {
	effect := ref.node
	if slices.Contains(effect.effectTargets, node) {
		return nil
	}
	effect.effectTargets = slices.Insert(effect.effectTargets, 0, node)
	return attachCurrentEffect(node, ref)
}

func (s *CurrentTree) DetachEffect(node, effect int) error {
	if _, err := s.currentNodeEffectHeader(node); err != nil {
		return err
	}
	if _, err := s.EffectKind(effect); err != nil {
		return err
	}
	return detachCurrentEffect(s.nodes[node], CurrentEffectReference{node: s.nodes[effect]})
}

func (s *CurrentTree) DetachEffectReference(node int, ref CurrentEffectReference) error {
	if _, err := s.currentNodeEffectHeader(node); err != nil {
		return err
	}
	if _, _, err := ref.Resolve(); err != nil {
		return err
	}
	if s.nodes[node].effectSnapshot {
		return unsupportedCurrent("CURRENT snapshot receiver cannot detach a live effect")
	}
	if s.effects != nil && s.effects != ref.node.effectIdentity.issuer {
		return errors.New("CURRENT effect detachment mixes process owners")
	}
	return detachCurrentEffect(s.nodes[node], ref)
}

func detachCurrentEffect(node *plotCurrentAV, ref CurrentEffectReference) error {
	header, err := currentNodeEffectsHeader(node)
	if err != nil {
		return err
	}
	cell := header.find(ref)
	if cell == nil {
		return nil
	}
	header.erase(cell)
	if err := detachCurrentEffectTarget(ref, node); err != nil {
		return err
	}
	header, err = currentNodeEffectsHeader(node)
	if err != nil {
		return err
	}
	if header.count == 0 {
		if err := retireCurrentEffectLinkHeader(header); err != nil {
			return err
		}
		node.effectLinks = currentEmptyNodeEffects
	}
	return nil
}

func detachCurrentEffectTarget(ref CurrentEffectReference, node *plotCurrentAV) error {
	effect := ref.node
	at := slices.Index(effect.effectTargets, node)
	if at < 0 {
		return nil
	}
	effect.effectTargets = slices.Delete(effect.effectTargets, at, at+1)
	return detachCurrentEffect(node, ref)
}

func (i *CurrentImport) linkCurrentNodeEffects() error {
	if i == nil || i.tree == nil || i.rig == nil || i.rig.geometry == nil {
		return errors.New("CURRENT effect Link has no import owner")
	}
	for _, object := range i.occurrences {
		if !i.tree.valid(object) || i.tree.nodes[object].origin != i {
			return errors.New("CURRENT effect Link has a foreign occurrence")
		}
		if i.tree.IsNode(object) {
			i.tree.nodes[object].effectLinksObserved = true
		}
	}
	for record := range i.rig.geometry.Walk.Records {
		if err := i.linkCurrentNodeEffectsRecord(record); err != nil {
			return err
		}
	}
	return nil
}

func (i *CurrentImport) linkCurrentNodeEffectsRecord(record int) error {
	for _, object := range i.records[record] {
		if !i.tree.IsNode(object) {
			continue
		}
		node := i.tree.nodes[object]
		node.effectLinksObserved = true
		if _, err := currentNodeEffectsHeader(node); err != nil {
			return err
		}
		for _, source := range node.record.References {
			if !strings.HasPrefix(source.Role, "effect[") || source.Value == -1 {
				continue
			}
			if source.Value < -1 {
				return errors.New("invalid negative CURRENT effect link")
			}
			effect, err := i.RecordObject(int(source.Value))
			if err != nil {
				return fmt.Errorf("CURRENT effect Link: %w", err)
			}
			if _, err := i.tree.EffectKind(effect); err != nil {
				return err
			}
			ref := CurrentEffectReference{node: i.tree.nodes[effect]}
			prependCurrentNodeEffect(node, ref)
			if err := attachCurrentEffectTarget(ref, node); err != nil {
				return err
			}
		}
	}
	return nil
}

func cloneCurrentNodeEffectMembers(source, target *CurrentTree, oldID, newID int, mapped map[*plotCurrentAV]*plotCurrentAV) error {
	if !source.IsNode(oldID) {
		return nil
	}
	header, err := source.currentNodeEffectHeader(oldID)
	if err != nil {
		return err
	}
	next := target.nodes[newID]
	next.effectLinksObserved = true
	for cell := header.tail; cell != nil; {
		ref, err := cell.borrow()
		if err != nil {
			return err
		}
		previous := cell.previous
		if ref.observation != nil {
			return unsupportedCurrent("native CURRENT clone cannot retain an immutable external effect observation")
		}
		if copy := mapped[ref.node]; copy != nil {
			ref = CurrentEffectReference{node: copy}
		}
		if err := target.AttachEffectReference(newID, ref); err != nil {
			return err
		}
		cell = previous
	}
	return nil
}

func cloneCurrentNodeEffects(source, target *CurrentTree, root int, objects map[int]int) error {
	mapped := make(map[*plotCurrentAV]*plotCurrentAV, len(objects))
	for old, next := range objects {
		mapped[source.nodes[old]] = target.nodes[next]
	}
	var process func(int) error
	process = func(oldID int) error {
		newID, exists := objects[oldID]
		if !exists {
			return errors.New("native effect process lacks its constructed AV")
		}
		old := source.nodes[oldID]
		if err := cloneCurrentNodeEffectMembers(source, target, oldID, newID, mapped); err != nil {
			return err
		}
		for _, child := range old.children {
			if child >= 0 {
				if err := process(child); err != nil {
					return err
				}
			}
		}
		owned, err := old.origin.nativeOwnedAVs(oldID)
		if err != nil {
			return err
		}
		for _, child := range owned {
			if err := process(child); err != nil {
				return err
			}
		}
		return nil
	}
	return process(root)
}
