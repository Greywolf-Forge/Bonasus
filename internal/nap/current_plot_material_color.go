// SPDX-License-Identifier: MIT
package nap

type currentPropertyControllerVisit struct {
	node *plotCurrentAV
	slot int
}

func (i *CurrentImport) samplePlotMaterialColor(id int32, owner int, at float32, visits ...currentPropertyControllerVisit) (bool, error) {
	if i == nil || !i.physicalSource || i.tree == nil || i.rig == nil || len(visits) == 0 {
		return false, nil
	}
	records := i.rig.geometry.Walk.Records
	if id < 0 || int(id) >= len(records) || records[id].Type != "NiMaterialColorController" {
		return false, nil
	}
	if len(visits) != 1 || visits[0].node == nil || visits[0].node.unitProperties == nil {
		return true, unsupportedCurrent("Plot MaterialColor lacks its reached Property cell")
	}
	visit := visits[0]
	properties := visit.node.unitProperties
	if visit.slot < 0 || visit.slot >= len(properties.local) {
		return true, unsupportedCurrent("Plot MaterialColor reached a missing Property cell")
	}
	ref := properties.local[visit.slot]
	if !visit.node.effectSnapshot {
		return false, nil
	}
	state, err := i.tree.requirePlotBaseUpdate()
	if err != nil {
		return true, err
	}
	c, err := i.plotMaterialColorController(state, visit, ref, owner, int(id))
	if err != nil {
		return true, err
	}
	var sample currentBlendPoint3Sample
	if i.managed != nil {
		if producer := i.managed.controllers[int(id)]; producer != nil {
			if producer.physical != c || i.managed.origin != i {
				return true, unsupportedCurrent("Plot MaterialColor disagrees with its copied canonical producer")
			}
			sample = i.managed.materialColorPoint3Sample(producer)
		}
	}
	call, revision := state.poseCall, state.revision
	return true, c.updateMaterialColorState(at, i.tree.clock, sample, func(selector uint16, point [3]float32) error {

		current, err := i.tree.requirePlotBaseUpdate()
		if err != nil {
			return err
		}
		if current != state || current.poseCall != call || current.revision != revision {
			return unsupportedCurrent("Plot MaterialColor lost its reached Base call")
		}
		return c.storePlotMaterialColor(state, selector, point)
	})
}

func (i *CurrentImport) plotMaterialColorController(state *currentPlotExecutionState, visit currentPropertyControllerVisit, ref currentUnitPropertyRef, owner, id int) (*currentTimeController, error) {
	tree, published := i.tree, state.publication.tree
	if tree == published || i.sourceRoot != nil || ref.origin != i || ref.record != int32(owner) ||
		ref.physicalProperty() != nil || !ref.controllerObserved || ref.generated != nil || ref.observation != nil ||
		ref.texturingPointer != nil || visit.node.unitProperties.physical || visit.node.unitProperties.retired {
		return nil, unsupportedCurrent("Plot MaterialColor requires its detached reached Property bank")
	}
	object := -1
	for index, node := range tree.nodes {
		if node == visit.node {
			object = index
			break
		}
	}
	if object < 0 || !published.valid(object) {
		return nil, unsupportedCurrent("Plot MaterialColor has no corresponding publication AV")
	}
	original := published.nodes[object]
	if original == nil || original.replaced || visit.node.replaced ||
		!original.effectSnapshot || !visit.node.effectSnapshot ||
		original.effectLifetime != nil || visit.node.effectLifetime != nil ||
		state.lineage.animation.avs[original] != visit.node || original.unitProperties == nil ||
		original.unitProperties.physical || original.unitProperties.retired || visit.slot >= len(original.unitProperties.local) {
		return nil, unsupportedCurrent("Plot MaterialColor lost its copied Property-list correspondence")
	}
	oldRef := original.unitProperties.local[visit.slot]
	if oldRef.origin == nil || oldRef.origin.tree != published || oldRef.origin.sourceRoot != nil ||
		!oldRef.origin.physicalSource || state.lineage.origins[oldRef.origin] != i || oldRef.record != ref.record ||
		oldRef.physicalProperty() != nil || oldRef.texturingPointer != nil || oldRef.generated != nil || oldRef.observation != nil || !oldRef.controllerObserved {
		return nil, unsupportedCurrent("Plot MaterialColor lost its publication Property namespace")
	}
	old, c := oldRef.controllerObservation, ref.controllerObservation
	seen := make(map[*currentTimeController]bool)
	for c != nil {
		if seen[c] {
			return nil, unsupportedCurrent("Plot MaterialColor reached a cyclic copied head/Next chain")
		}
		seen[c] = true
		if old == nil || state.lineage.animation.controllers[old] != c || c == old || c.record != old.record {
			return nil, unsupportedCurrent("Plot MaterialColor lost its exact copied head/Next chain")
		}
		if c.record == id {
			if !c.life.snapshot || c.life.references != 0 || c.life.terminal || c.life.retired ||
				c.life.kind != "NiMaterialColorController" || !c.loaded || !c.linked || c.state == nil ||
				!old.life.snapshot || old.life.terminal || old.life.retired || old.state == nil || c.state == old.state {
				return nil, unsupportedCurrent("Plot MaterialColor lacks its completed copied controller and clock")
			}
			if i.controls == nil || i.controls.source == nil {
				return nil, unsupportedCurrent("Plot MaterialColor lacks its copied playback")
			}
			for index, channel := range i.controls.source.channels {
				if channel.physicalController == c && (index >= len(i.controls.states) || c.state != &i.controls.states[index]) {
					return nil, unsupportedCurrent("Plot MaterialColor lost its copied playback clock alias")
				}
			}
			return c, nil
		}
		old, c = old.next, c.next
	}
	return nil, unsupportedCurrent("Plot MaterialColor record is outside its reached copied head/Next chain")
}

func (c *currentTimeController) storePlotMaterialColor(state *currentPlotExecutionState, selector uint16, point [3]float32) error {

	ref := c.propertySnapshot
	if c.propertyTarget != nil {
		return unsupportedCurrent("Plot MaterialColor cannot call a physical Property setter")
	}
	material, err := snapshotMaterialTarget(ref, state.tree)
	if err != nil {
		return err
	}
	var original *CurrentImport
	for from, to := range state.lineage.origins {
		if to == ref.origin {
			original = from
			break
		}
	}
	if original == nil || original.tree != state.publication.tree || original.sourceRoot != nil ||
		ref.origin.sourceRoot != nil || !ref.origin.physicalSource || original.controls == ref.origin.controls {
		return unsupportedCurrent("Plot MaterialColor target is outside its exact copied bank")
	}
	before, err := snapshotMaterialTarget(&currentUnitPropertyRef{origin: original, record: ref.record}, state.publication.tree)
	if err != nil || before == material {
		return unsupportedCurrent("Plot MaterialColor target aliases a publication or foreign bank")
	}
	for _, value := range point {
		if !finite32(value) {
			return unsupportedCurrent("physical MaterialColor unordered Point3 clamp is not qualified")
		}
	}
	storeCurrentMaterialColor(material, selector, point, func() {
		ref.origin.controls.incrementCurrentMaterialRevision(ref.record, material)
	})
	return nil
}
