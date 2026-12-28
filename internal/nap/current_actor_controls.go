// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
	"slices"
	"strings"
)

type currentCreatedController struct {
	physical *currentTimeController
	owner    int
	kind     string
	single   *currentSingleController
	morph    *currentCreatedMorph
}

func (a *currentControllerBank) controllerChain(owner int) ([]int32, error) {
	if chain, ok := a.chains[owner]; ok {
		return chain, nil
	}
	chain, err := currentControllerChainForImport(a.origin.rig.geometry.Walk.Records, owner, a.origin.physicalSource)
	if err != nil {
		return nil, err
	}
	if a.chains == nil {
		a.chains = make(map[int][]int32)
	}
	a.chains[owner] = chain
	return chain, nil
}

func (a *currentControllerBank) controllerKind(id int32) string {
	if made, ok := a.created[int(id)]; ok {
		return made.kind
	}
	records := a.origin.rig.geometry.Walk.Records
	if id < 0 || int(id) >= len(records) {
		return ""
	}

	if records[id].Type == "NiKeyframeController" {
		return "NiTransformController"
	}
	return records[id].Type
}

func (a *currentControllerBank) createController(owner int, kind string) (*currentManagedController, error) {
	chain, err := a.controllerChain(owner)
	if err != nil {
		return nil, err
	}
	id := a.nextControllerID()
	if id > math.MaxInt32 {
		return nil, errors.New("CURRENT physical controller handle exhausted")
	}
	producer := &currentManagedController{source: id, bank: a}
	if a.created == nil {
		a.created = make(map[int]currentCreatedController)
	}
	a.created[id] = currentCreatedController{owner: owner, kind: kind}
	a.controllers[id] = producer

	a.chains[owner] = append([]int32{int32(id)}, chain...)
	return producer, nil
}

func (a *currentControllerBank) detachController(owner int, id int32) {
	chain := a.chains[owner]
	if slot := slices.Index(chain, id); slot >= 0 {
		a.chains[owner] = append(slices.Clone(chain[:slot]), chain[slot+1:]...)
	}
	a.removed[int(id)] = true
}

func (a *currentControllerBank) recalculateSelective(master int) error {
	return a.recalculateSelectiveStores(master, false)
}

func (a *currentControllerBank) recalculateSelectiveStores(master int, reached bool) error {
	tree := a.origin.tree
	flags := make(map[int]uint16)
	var visit func(int) (bool, error)
	visit = func(id int) (bool, error) {
		if !tree.valid(id) {
			return false, errors.New("selective update reached absent CURRENT object")
		}
		node := tree.nodes[id]
		store := func(value uint16) {
			if reached {
				node.flags = value
				a.actor.recordSelectSelective(node, value)
			} else {
				flags[id] = value
			}
		}
		switch node.record.Type {
		case "NiParticleSystem":

			store(node.flags&^uint16(0x1e) | 0x0e)
			return false, nil
		case "NiNode", "NiSortAdjustNode", "NiBillboardNode", "NiTriShape", "NiTriStrips",
			"NiSwitchNode", "NiLODNode",
			"NiParticles", "NiAutoNormalParticles", "NiRotatingParticles",
			"NiCamera", "NiLight", "NiPointLight", "NiSpotLight", "NiDirectionalLight", "NiAmbientLight", "NiTextureEffect":

		default:
			return false, unsupportedCurrent("selective update requires the typed operator for %s", node.record.Type)
		}
		kinds, propertyControlled, err := a.selectiveControllers(node)
		if err != nil {
			return false, err
		}
		transform := false
		for _, kind := range kinds {
			switch kind {
			case "NiTransformController", "NiKeyframeController", "NiLookAtController", "NiPathController":
				transform = true
			case "NiControllerManager", "NiMultiTargetTransformController", "NiVisController", "NiAlphaController", "NiMaterialColorController", "NiTextureTransformController", "NiLightDimmerController", "NiLightColorController", "NiFloatExtraDataController", "NiGeomMorpherController", "NiUVController", "NiFlipController",
				"NiParticleSystemController":
			default:
				return false, unsupportedCurrent("selective update lacks controller %s transform classification", kind)
			}
		}
		rigid := true
		for _, child := range node.children {
			if child < 0 {
				continue
			}
			childRigid, err := visit(child)
			if err != nil {
				return false, err
			}
			rigid = rigid && childRigid
		}
		value := node.flags&^uint16(0x1e) | 0x06
		if propertyControlled {
			value |= 0x08
		}
		if rigid {
			value |= 0x10
		}
		store(value)
		return rigid && !transform && node.skin == nil, nil
	}
	if _, err := visit(master); err != nil {
		return err
	}

	for id, value := range flags {
		tree.nodes[id].flags = value
	}
	return nil
}

func (a *currentControllerBank) selectiveControllers(node *plotCurrentAV) (kinds []string, property bool, err error) {
	if node.origin == a.origin && !node.replaced {
		chain, err := a.controllerChain(node.source)
		if err != nil {
			return nil, false, err
		}
		for _, producer := range chain {
			kinds = append(kinds, a.controllerKind(producer))
		}
		for _, ref := range node.record.References {
			if ref.Value < 0 || !strings.HasPrefix(ref.Role, "property[") {
				continue
			}
			chain, err := a.controllerChain(int(ref.Value))
			if err != nil {
				return nil, false, err
			}
			property = property || len(chain) != 0
		}
		return kinds, property, nil
	}
	if node.origin != nil && !node.origin.physicalSource {
		return nil, false, unsupportedCurrent("selective update reached a model without physical controllers")
	}
	for c := node.controller; c != nil; c = c.next {
		kinds = append(kinds, c.life.kind)
	}
	local, err := node.unitLocalProperties()
	if err != nil {
		return nil, false, err
	}
	for _, ref := range local.local {
		p := ref.physicalProperty()
		property = property || p != nil && p.controller != nil
	}
	return kinds, property, nil
}
