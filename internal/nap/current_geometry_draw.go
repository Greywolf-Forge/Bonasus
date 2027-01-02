// SPDX-License-Identifier: MIT
package nap

import "fmt"

func (s *CurrentTree) WithOrdinaryDraw(root int, camera CurrentCullCamera, model func(int, float32, bool) error, consume func(*CurrentCullPass) error) error {
	if consume == nil {
		return unsupportedCurrent("ordinary draw requires a synchronous consumer")
	}
	return s.WithOrdinaryCull(root, camera, model, func(pass *CurrentCullPass) error {
		for _, row := range pass.rows {
			if err := row.tree.prepareReachedGeometry(row.object); err != nil {
				return err
			}
		}
		return consume(pass)
	})
}

func (s *CurrentTree) prepareReachedGeometry(id int) error {
	n := s.nodes[id]
	if n.shape == nil || n.origin == nil || n.replaced {
		return nil
	}
	for c := n.controller; c != nil; c = c.next {
		if c.uv != nil || c.morph != nil {
			return n.origin.PrepareGeometryDraw(id)
		}
	}
	return nil
}

func (i *CurrentImport) PrepareGeometryDraw(object int) error {
	if i == nil || i.tree == nil || !i.tree.valid(object) {
		return fmt.Errorf("deferred draw requires a physical CURRENT object")
	}
	node := i.tree.nodes[object]
	if node.record != nil && node.record.Type == "NiParticleMeshes" {
		return unsupportedCurrent("legacy Mesh deferred Draw requires its actual mesh caller")
	}
	if node.origin != i || node.replaced || (node.shape == nil && !node.legacyParticle()) {
		return unsupportedCurrent("deferred draw object lacks its imported physical geometry")
	}
	legacy := node.legacyParticle()
	records := i.rig.geometry.Walk.Records
	owner := node.source
	head := recordLink(records[owner], "controller")
	bank := i.managed
	if bank == nil && i.actor != nil {
		bank = i.actor.currentControllerBank
	}
	if bank != nil && !legacy {
		chain, err := bank.controllerChain(owner)
		if err != nil {
			return err
		}
		head = -1
		if len(chain) > 0 {
			head = chain[0]
		}
	}

	if legacy {
		if !i.physicalSource || node.effectSnapshot || node.geometry == nil ||
			node.effectLifetime == nil || node.effectLifetime.terminal || node.effectLifetime.retired {
			return unsupportedCurrent("legacy deferred draw requires its physical SOURCE Geometry")
		}
		head = -1
		if node.controller != nil {
			head = int32(node.controller.record)
		}
	}
	next := func(id int32) (int32, error) {
		if legacy {
			c, err := currentLegacyDeferredController(node, id)
			if err != nil {
				return -1, err
			}
			if c.next == nil {
				return -1, nil
			}
			return int32(c.next.record), nil
		}
		if bank != nil {
			chain, err := bank.controllerChain(owner)
			if err != nil {
				return -1, err
			}
			for slot, current := range chain {
				if current == id {
					if slot+1 < len(chain) {
						return chain[slot+1], nil
					}
					return -1, nil
				}
			}
			return -1, unsupportedCurrent("deferred controller was detached during its non-reentrant draw visit")
		}
		if id < 0 || int(id) >= len(records) {
			return -1, fmt.Errorf("deferred draw controller outside source")
		}
		return recordLink(records[id], "next"), nil
	}
	visit := func(id int32) error {
		kind := ""
		if legacy {
			c, err := currentLegacyDeferredController(node, id)
			if err != nil {
				return err
			}
			kind = c.life.kind
		} else if bank != nil {
			kind = bank.controllerKind(id)
		} else if id >= 0 && int(id) < len(records) {
			kind = records[id].Type
		}
		switch kind {
		case "NiParticleSystemController":
			if !legacy {
				return unsupportedCurrent("legacy ParticleSystemController +58 requires its actual legacy Geometry")
			}
			c, err := currentLegacyDeferredController(node, id)
			if err != nil {
				return err
			}
			if c.legacyParticle == nil {
				return unsupportedCurrent("legacy deferred controller lacks its physical PSC body")
			}
			return nil
		case "NiUVController":
			return i.deferPhysicalUV(id, object)
		case "NiGeomMorpherController":
			return i.deformCurrentMorph(id)
		case "NiTransformController", "NiKeyframeController", "NiMultiTargetTransformController", "NiAlphaController", "NiVisController", "NiTextureTransformController", "NiMaterialColorController", "NiLightDimmerController", "NiLightColorController", "NiLookAtController", "NiPathController", "NiFlipController", "NiFloatExtraDataController", "NiBoneLODController":

			return nil
		default:
			return unsupportedCurrent("deferred draw requires the %s controller operator", kind)
		}
	}
	return currentVisitDeferredChain(head, next, func(id int32) error {
		return i.visitController(id, func() error { return visit(id) })
	})
}

func currentLegacyDeferredController(node *plotCurrentAV, id int32) (*currentTimeController, error) {
	seen := make(map[*currentTimeController]bool)
	for c := node.controller; c != nil; c = c.next {
		if seen[c] {
			return nil, fmt.Errorf("cycle in physical legacy deferred controller ownership")
		}
		seen[c] = true
		if c.record != int(id) {
			continue
		}
		if c.life.terminal || c.life.snapshot || !c.loaded || !c.linked {
			return nil, unsupportedCurrent("legacy deferred controller lacks its live loaded/linked receiver")
		}
		return c, nil
	}
	return nil, unsupportedCurrent("legacy deferred controller left its physical Head/Next owner")
}

func currentVisitDeferredChain(head int32, next func(int32) (int32, error), visit func(int32) error) error {
	seen := make(map[int32]bool)
	for id := head; id >= 0; {
		if seen[id] {
			return fmt.Errorf("cycle in physical deferred controller chain")
		}
		seen[id] = true
		if err := visit(id); err != nil {
			return err
		}
		following, err := next(id)
		if err != nil {
			return err
		}
		id = following
	}
	return nil
}
