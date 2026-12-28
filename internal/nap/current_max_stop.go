// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"strings"
)

func (s *CurrentTree) MaxControllerStop(root int) (float32, error) {
	var maximum float32
	path := make(map[int]bool)
	var visit func(int) error
	visit = func(object int) error {
		if s == nil || !s.valid(object) {
			return fmt.Errorf("CURRENT max Stop reached invalid AV %d", object)
		}
		if path[object] {
			return fmt.Errorf("CURRENT max Stop reached AV cycle at %d", object)
		}
		path[object] = true
		defer delete(path, object)
		node := s.nodes[object]
		if node.record == nil {
			return fmt.Errorf("CURRENT max Stop AV %d has no physical header", object)
		}
		if node.replaced {
			return unsupportedCurrent("CURRENT max Stop requires the replacement's physical controller/property headers")
		}
		if origin := node.origin; origin != nil {
			if origin.tree != s {
				return fmt.Errorf("CURRENT max Stop AV %d has a foreign import", object)
			}
		}
		if err := currentMaxStopAVChain(node, object, &maximum); err != nil {
			return err
		}

		var isNode bool
		switch node.record.Type {
		case "NiNode", "NiSortAdjustNode", "NiBillboardNode", "NiSwitchNode", "NiLODNode", "FxWidget", "FxButton", "FxRadioButton":
			isNode = true
		case "NiCamera", "NiTriShape", "NiTriStrips", "NiPointLight", "NiTextureEffect", "NiAmbientLight", "NiDirectionalLight", "NiSpotLight",
			"NiParticleSystem", "NiMeshParticleSystem", "NiParticles", "NiAutoNormalParticles", "NiRotatingParticles":
		default:
			return unsupportedCurrent("CURRENT max Stop requires qualified %s AV/Node RTTI", node.record.Type)
		}
		for family := 0; family < 12; family++ {
			property, err := currentMaxStopProperty(node, family)
			if err != nil {
				return err
			}
			if err := currentMaxStopPropertyChain(property, &maximum); err != nil {
				return err
			}

		}
		if isNode {
			for _, child := range node.children {
				if child == -1 {
					continue
				}
				if err := visit(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	err := visit(root)
	return maximum, err
}

func currentMaxStopProperty(node *plotCurrentAV, family int) (currentUnitPropertyRef, error) {
	match := func(ref currentUnitPropertyRef) (bool, error) {

		if !ref.present() {
			return false, nil
		}
		if physical := ref.physicalProperty(); physical != nil {
			if physical.terminal || physical.retired {
				return false, unsupportedCurrent("CURRENT max Stop reached a terminal property header")
			}
		} else if ref.observation == nil && ref.generated == nil &&
			(ref.origin == nil || ref.origin.rig == nil || ref.origin.rig.geometry == nil) {
			return false, fmt.Errorf("CURRENT max Stop property has no physical source")
		}
		kind, err := ref.kind()
		if err != nil {
			return false, fmt.Errorf("CURRENT max Stop property: %w", err)
		}
		got, ok := currentMaxStopPropertyFamily(kind)
		if !ok {
			return false, unsupportedCurrent("CURRENT max Stop requires %s property GetType", kind)
		}
		return got == family, nil
	}
	if node.unitProperties != nil {
		for _, ref := range node.unitProperties.local {
			found, err := match(ref)
			if err != nil {
				return currentUnitPropertyRef{}, err
			}
			if found {
				return ref, nil
			}
		}

		return currentUnitPropertyRef{}, nil
	}
	for index := len(node.record.References) - 1; index >= 0; index-- {
		raw := node.record.References[index]
		if !strings.HasPrefix(raw.Role, "property[") || raw.Value == -1 {
			continue
		}
		if node.origin == nil {
			return currentUnitPropertyRef{}, unsupportedCurrent("CURRENT max Stop local property lacks its physical import")
		}
		ref := currentUnitPropertyRef{origin: node.origin, record: raw.Value}
		found, err := match(ref)
		if err != nil {
			return currentUnitPropertyRef{}, err
		}
		if found {
			return ref, nil
		}
	}
	return currentUnitPropertyRef{}, nil
}

func currentMaxStopPropertyFamily(kind string) (int, bool) {
	switch kind {
	case "NiAlphaProperty":
		return 0, true
	case "NiDitherProperty":
		return 1, true
	case "NiFogProperty":
		return 2, true
	case "NiMaterialProperty":
		return 3, true
	case "NiRendererSpecificProperty":
		return 4, true
	case "NiShadeProperty":
		return 5, true
	case "NiSpecularProperty":
		return 6, true
	case "NiStencilProperty":
		return 7, true
	case "NiTexturingProperty":
		return 8, true
	case "NiVertexColorProperty":
		return 9, true
	case "NiWireframeProperty":
		return 10, true
	case "NiZBufferProperty":
		return 11, true
	}
	return 0, false
}

func currentMaxStopAVChain(node *plotCurrentAV, object int, maximum *float32) error {
	origin := node.origin
	physical := origin != nil && origin.physicalSource
	if physical || node.controller != nil || (node.effectLifetime != nil && node.effectLifetime.controllerLinked) {
		if node.effectSnapshot {

			if node.controller == nil && recordLink(*node.record, "controller") != -1 {
				return unsupportedCurrent("CURRENT max Stop snapshot lacks its observed NULL controller head")
			}
		} else {
			life := node.effectLifetime
			if life == nil || life.terminal || life.retired {
				return unsupportedCurrent("CURRENT max Stop requires a live physical AV header")
			}
			if !life.controllerLinked && (node.controller != nil || recordLink(*node.record, "controller") != -1) {
				return unsupportedCurrent("CURRENT max Stop requires the AV's actual owning controller head")
			}
		}
		return currentMaxStopPhysicalChain(node.controller, maximum)
	}
	if err := currentMaxStopManagedHead(origin); err != nil {
		return err
	}
	if origin != nil && origin.actor != nil && origin.actor.currentActorManager.master == object {
		return unsupportedCurrent("CURRENT max Stop requires the Actor master's physical Manager header")
	}
	return currentMaxStopChain(origin, node.record, node.source, maximum)
}

func currentMaxStopPropertyChain(ref currentUnitPropertyRef, maximum *float32) error {
	if ref.controllerObserved {
		return currentMaxStopPhysicalChain(ref.controllerObservation, maximum)
	}
	if p := ref.physicalProperty(); p != nil {
		if p.terminal || p.retired || (!p.controllerLinked && (p.controller != nil || (p.baseLinked && p.controllerRef != -1))) {
			return unsupportedCurrent("CURRENT max Stop requires the property's actual owning controller head")
		}
		return currentMaxStopPhysicalChain(p.controller, maximum)
	}
	if ref.origin == nil {
		return nil
	}
	if ref.origin.physicalSource {
		return unsupportedCurrent("CURRENT max Stop property lacks its actual physical header")
	}
	if err := currentMaxStopManagedHead(ref.origin); err != nil {
		return err
	}
	record := &ref.origin.rig.geometry.Walk.Records[ref.record]
	return currentMaxStopChain(ref.origin, record, int(ref.record), maximum)
}

func currentMaxStopPhysicalChain(head *currentTimeController, maximum *float32) error {
	seen := make(map[*currentTimeController]bool)
	for c := head; c != nil; c = c.next {
		if seen[c] {
			return fmt.Errorf("CURRENT max Stop reached a physical controller cycle")
		}
		seen[c] = true
		if c.life.terminal || c.life.retired {
			return unsupportedCurrent("CURRENT max Stop reached a terminal controller header")
		}
		if c.clock.Stop > *maximum {
			*maximum = c.clock.Stop
		}
	}
	return nil
}

func currentMaxStopManagedHead(origin *CurrentImport) error {
	if origin == nil || (origin.actor == nil && origin.managed == nil) {
		return nil
	}
	if origin.actor == nil || origin.actor.currentActorManager == nil || origin.managed == nil ||
		origin.actor.currentActorManager.currentControllerBank != origin.managed {
		return unsupportedCurrent("CURRENT max Stop requires the retained managed object head")
	}
	return nil
}

func currentMaxStopChain(origin *CurrentImport, record *NIFRecordRange, owner int, maximum *float32) error {
	seen := make(map[int32]bool)
	read := func(id int32) error {
		if seen[id] {
			return fmt.Errorf("CURRENT max Stop reached controller cycle at %d", id)
		}
		seen[id] = true
		stop, err := currentMaxStopHeader(origin, id)
		if err != nil {
			return err
		}
		if stop > *maximum {
			*maximum = stop
		}
		return nil
	}
	if origin != nil && origin.managed != nil {
		if origin.managed.origin != origin {
			return fmt.Errorf("CURRENT max Stop controller bank has a foreign import")
		}
		if chain, retained := origin.managed.chains[owner]; retained {
			for _, id := range chain {
				if err := read(id); err != nil {
					return err
				}
			}
			return nil
		}
	}

	for id := recordLink(*record, "controller"); id != -1; {
		if err := read(id); err != nil {
			return err
		}
		if int(id) >= len(origin.rig.geometry.Walk.Records) {
			return unsupportedCurrent("CURRENT max Stop created controller #%d lacks its retained Next", id)
		}
		id = recordLink(origin.rig.geometry.Walk.Records[id], "next")
	}
	return nil
}

func currentMaxStopHeader(origin *CurrentImport, id int32) (float32, error) {
	if origin == nil || origin.rig == nil || origin.rig.geometry == nil {
		return 0, unsupportedCurrent("CURRENT max Stop controller lacks its physical import")
	}
	records := origin.rig.geometry.Walk.Records
	var made currentCreatedController
	var created bool
	if origin.managed != nil {
		made, created = origin.managed.created[int(id)]
	}
	if id < 0 || (!created && int(id) >= len(records)) {
		return 0, fmt.Errorf("CURRENT max Stop reached invalid controller %d", id)
	}
	if origin.runtime != nil {
		return 0, unsupportedCurrent("CURRENT max Stop requires runtime-owned controller #%d header", id)
	}
	if created {

		return 0, unsupportedCurrent("CURRENT max Stop requires created %s #%d header", made.kind, id)
	}
	if light := origin.lightControls[id]; light != nil {
		return light.channel.clock.Stop, nil
	}
	if controls := origin.controls; controls != nil {
		if controls.source != nil {
			for _, channel := range controls.source.channels {
				if channel.controller == id {
					return channel.clock.Stop, nil
				}
			}
		}
	}

	if clock := currentControllerClock(&records[id]); clock != nil {
		return clock.Stop, nil
	}
	return 0, unsupportedCurrent("CURRENT max Stop requires controller #%d %s header", id, records[id].Type)
}
