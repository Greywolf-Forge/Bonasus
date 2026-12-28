// SPDX-License-Identifier: MIT
package nap

type CurrentPlotParticleSystem struct {
	state  *currentPlotExecutionState
	call   *currentPlotPoseCall
	node   *plotCurrentAV
	object int
}

type CurrentPlotParticleSystemRuntime interface {
	RequestPlotParticleSystemReset(CurrentPlotParticleSystem) error
	UpdatePlotParticleSystem(CurrentPlotParticleSystem, float32) error
}

func (i *CurrentImport) PlotParticleSystem(occurrence int) (CurrentPlotParticleSystem, error) {
	if i == nil || i.tree == nil || occurrence < 0 || occurrence >= len(i.occurrences) {
		return CurrentPlotParticleSystem{}, unsupportedCurrent("Plot particle System lacks its copied occurrence")
	}
	object := i.occurrences[occurrence]
	if err := i.tree.requirePlotBaseUpdateAV(object); err != nil {
		return CurrentPlotParticleSystem{}, err
	}
	node := i.tree.nodes[object]
	if node.origin != i || node.occurrence != occurrence ||
		(node.record.Type != "NiParticleSystem" && node.record.Type != "NiMeshParticleSystem") {
		return CurrentPlotParticleSystem{}, unsupportedCurrent("Plot particle System lacks its exact concrete value receiver")
	}
	state := i.tree.plotExecution
	return CurrentPlotParticleSystem{state: state, call: state.poseCall, node: node, object: object}, nil
}

func (r CurrentPlotParticleSystem) Borrow(origin *CurrentImport) (int, int32, error) {
	if r.state == nil || origin == nil || origin.tree == nil || r.node == nil {
		return -1, -1, unsupportedCurrent("Plot particle System has no exact execution borrow")
	}
	state, err := origin.tree.requirePlotBaseUpdate()
	if err != nil {
		return -1, -1, err
	}
	if state != r.state || state.poseCall != r.call {
		return -1, -1, unsupportedCurrent("Plot particle System borrow passed its Base call")
	}
	if err := origin.tree.requirePlotBaseUpdateAV(r.object); err != nil {
		return -1, -1, err
	}
	if origin.tree.nodes[r.object] != r.node || r.node.origin != origin ||
		r.node.occurrence < 0 || r.node.occurrence >= len(origin.occurrences) ||
		origin.occurrences[r.node.occurrence] != r.object {
		return -1, -1, unsupportedCurrent("Plot particle System borrow changed its copied mapping")
	}
	if r.node.record.Type != "NiParticleSystem" && r.node.record.Type != "NiMeshParticleSystem" {
		return -1, -1, unsupportedCurrent("Plot particle System borrow changed its concrete receiver")
	}
	return r.node.occurrence, int32(r.node.record.Index), nil
}

func (s *CurrentTree) requirePlotParticleController(object int, c *currentTimeController) error {
	if err := s.requirePlotBaseUpdateAV(object); err != nil {
		return err
	}
	if c == nil || !c.life.snapshot || c.life.terminal || c.life.retired || !c.loaded || !c.linked {
		return unsupportedCurrent("Plot particle controller lacks its copied reached body")
	}
	state := s.plotExecution
	original := state.publication.tree.nodes[object]
	copy := s.nodes[object]
	seen := make(map[*currentTimeController]bool)
	found := false
	for at := copy.controller; at != nil; at = at.next {
		if seen[at] {
			return unsupportedCurrent("Plot particle controller reaches a cyclic copied head")
		}
		seen[at] = true
		if at == c {
			found = true
			break
		}
	}
	if !found {
		return unsupportedCurrent("Plot particle controller is outside its copied hosting head")
	}
	seen = make(map[*currentTimeController]bool)
	for at := original.controller; at != nil; at = at.next {
		if seen[at] {
			return unsupportedCurrent("Plot particle controller reaches a cyclic publication head")
		}
		seen[at] = true
		if state.lineage.animation.controllers[at] == c {
			if state.lineage.animation.avs[at.target] != c.target || (at.target != nil && c.target == nil) {
				return unsupportedCurrent("Plot particle controller Target lost its exact Clone correspondence")
			}
			return nil
		}
	}
	return unsupportedCurrent("Plot particle controller has no corresponding publication allocation")
}

func (i *CurrentImport) updatePlotParticleSystemController(c *currentTimeController, object int, caller float32, cache *InlineTimeCache) error {
	if i == nil || i.tree == nil || !i.tree.valid(object) || i.tree.nodes[object].origin != i {
		return unsupportedCurrent("Plot particle controller lacks its hosting import")
	}
	if err := i.tree.requirePlotParticleController(object, c); err != nil {
		return err
	}
	if c.particle == nil || c.state != &c.particle.clock {
		return unsupportedCurrent("Plot particle controller lacks its sole copied clock")
	}
	resolve := func(node *plotCurrentAV) (CurrentPlotParticleSystem, CurrentPlotParticleSystemRuntime, error) {
		if err := i.tree.requirePlotParticleController(object, c); err != nil {
			return CurrentPlotParticleSystem{}, nil, err
		}
		if node == nil || node.origin == nil || node.origin.tree != i.tree {
			return CurrentPlotParticleSystem{}, nil, unsupportedCurrent("Plot particle controller Target is outside its execution")
		}
		target, err := node.origin.PlotParticleSystem(node.occurrence)
		if err != nil {
			return CurrentPlotParticleSystem{}, nil, err
		}
		if target.node != node {
			return CurrentPlotParticleSystem{}, nil, unsupportedCurrent("Plot particle Target changed its copied AV")
		}
		runtime, ok := node.origin.runtime.(CurrentPlotParticleSystemRuntime)
		if !ok {
			return CurrentPlotParticleSystem{}, nil, unsupportedCurrent("Plot particle Target lacks its typed value runtime")
		}
		return target, runtime, nil
	}
	return c.updateParticleSystemController(caller, cache,
		func(node *plotCurrentAV) error {
			target, runtime, err := resolve(node)
			if err != nil {
				return err
			}
			return runtime.RequestPlotParticleSystemReset(target)
		},
		func(node *plotCurrentAV, at float32) error {
			target, runtime, err := resolve(node)
			if err != nil {
				return err
			}
			return runtime.UpdatePlotParticleSystem(target, at)
		})
}

func (i *CurrentImport) sampleCurrentParticleSystemController(id int32, object int, caller float32) (bool, error) {
	if i == nil || !i.physicalSource {
		return false, nil
	}
	records := i.rig.geometry.Walk.Records
	if id < 0 || int(id) >= len(records) || !isCurrentParticleSystemControllerKind(records[id].Type) {
		return false, nil
	}
	ref, err := i.ControllerReference(int(id))
	if err != nil {
		return true, err
	}

	copiedHost := i.tree != nil && i.tree.valid(object) && i.tree.nodes[object].effectSnapshot
	if copiedHost || ref.controller != nil && ref.controller.life.snapshot {
		return true, i.updatePlotParticleSystemController(ref.controller, object, caller, i.tree.clock)
	}
	return true, ref.controller.updatePhysicalParticleSystemController(caller, i.tree.clock)
}

func (r CurrentPlotParticleSystem) ResetControllers() error {
	if r.node == nil {
		return unsupportedCurrent("Plot particle Reset has no copied System")
	}
	if _, _, err := r.Borrow(r.node.origin); err != nil {
		return err
	}
	return resetParticleSystemControllerHead(r.node.controller, func(c *currentTimeController) error {
		return r.state.tree.requirePlotParticleController(r.object, c)
	})
}
