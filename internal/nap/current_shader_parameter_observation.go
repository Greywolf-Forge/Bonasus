// SPDX-License-Identifier: MIT
package nap

import (
	"slices"

	"bonasusx5/internal/fxscan"
)

type CurrentShaderParameterRequest struct {
	state *currentShaderParameterRequestState
}

type currentShaderParameterRequestState struct {
	tree    *CurrentTree
	root    int
	request *plotCurrentCloneRequest
	applied bool
	closed  bool
	entries map[currentShaderParameterKey]currentShaderParameterEntry
	result  *CurrentShaderParameterResult
}

type CurrentShaderParameterResult struct {
	request  *plotCurrentCloneRequest
	entries  map[currentShaderParameterKey]currentShaderParameterEntry
	consumed bool
}

type currentShaderParameterKey struct {
	cull      CurrentCullProjection
	view      CurrentView
	object    int
	parameter int
}

type currentShaderParameterEntry struct {
	geometry  CurrentGeometryDrawBorrow
	selection CurrentShaderSelection
	owner     *currentShaderEffect
	effect    *fxscan.CompiledEffect
	value     CurrentShaderParameterSnapshot
}

type CurrentShaderParameterObservation struct {
	role    *CurrentTree
	root    int
	entries map[currentShaderParameterKey]currentShaderParameterEntry
	sealed  bool
	rows    map[*currentDrawObservation]currentShaderRowAssociation
	globals *CurrentShaderGlobalObservation
}

func (s *currentShaderParameterRequestState) close() {
	s.closed = true
	s.tree, s.entries = nil, nil
}

func (r CurrentShaderParameterRequest) Apply(call func(CurrentShaderDrawRole) error) (*CurrentShaderParameterResult, error) {
	s := r.state
	if s == nil || s.closed || s.applied || s.tree == nil || call == nil {
		return nil, unsupportedCurrent("shader parameter request is absent, closed or already applied")
	}
	s.applied = true
	defer s.close()
	if err := s.tree.withShaderDrawRole(s.root, s.request, func(role CurrentShaderDrawRole) error {
		role.state.parameters = s
		return call(role)
	}); err != nil {
		return nil, err
	}
	s.result = &CurrentShaderParameterResult{request: s.request, entries: s.entries}
	return s.result, nil
}

func (e CurrentGeometryTextureExecution) CaptureParameter(index int) error {
	selection, selected, err := e.Selection()
	if err != nil {
		return err
	}
	if !selected {
		return unsupportedCurrent("parameter capture requires its reached selected BC")
	}
	role := e.state.role
	request := role.parameters
	if request == nil || !request.applied || request.closed || request.tree != role.tree {
		return unsupportedCurrent("parameter capture requires the active renderer request")
	}
	key := currentShaderParameterKey{view: role.view, object: role.object, parameter: index, cull: role.cull}
	if _, duplicate := request.entries[key]; duplicate {
		return unsupportedCurrent("shader parameter descriptor was already captured for this occurrence")
	}
	value, err := selection.Technique.ParameterSnapshot(index)
	if err != nil {
		return err
	}
	geometry, err := borrowCurrentGeometryDraw(e.state.node)
	if err != nil {
		return err
	}
	if request.entries == nil {
		request.entries = make(map[currentShaderParameterKey]currentShaderParameterEntry)
	}
	request.entries[key] = currentShaderParameterEntry{
		geometry: geometry, selection: selection, owner: selection.Technique.owner,
		effect: selection.Technique.effect, value: value,
	}
	return nil
}

func (s *CurrentTree) SnapshotShaderDrawRole(
	root int,
	execute func(CurrentShaderParameterRequest) (*CurrentShaderParameterResult, error),
	clone func() (*CurrentTree, error),
	capture ...func() ([]*CurrentNamedSkinDrawObservation, *CurrentShaderGlobalObservation, CurrentRigidDrawClass, error),
) (*CurrentTree, *CurrentShaderParameterObservation, error) {
	return s.SnapshotUnitShaderDrawRole(root, execute, clone, nil, capture...)
}

func (s *CurrentTree) SnapshotUnitShaderDrawRole(
	root int,
	execute func(CurrentShaderParameterRequest) (*CurrentShaderParameterResult, error),
	clone func() (*CurrentTree, error),
	rigid func() []*CurrentNamedRigidDrawObservation,
	capture ...func() ([]*CurrentNamedSkinDrawObservation, *CurrentShaderGlobalObservation, CurrentRigidDrawClass, error),
) (*CurrentTree, *CurrentShaderParameterObservation, error) {
	callbacks := make([]func() ([]*currentDrawObservation, *CurrentShaderGlobalObservation, CurrentRigidDrawClass, error), len(capture))
	for index, call := range capture {
		if call == nil {
			continue
		}
		callbacks[index] = func() ([]*currentDrawObservation, *CurrentShaderGlobalObservation, CurrentRigidDrawClass, error) {
			rows, globals, family, err := call()
			var bases []*currentDrawObservation
			if rows != nil {
				bases = make([]*currentDrawObservation, len(rows))
				for i, row := range rows {
					bases[i] = row.shaderRoleRow()
				}
			}
			if rigid != nil && family == 0 && err == nil {
				for _, row := range rigid() {
					bases = append(bases, row.shaderRoleRow())
				}
			}
			return bases, globals, family, err
		}
	}
	return s.snapshotShaderDrawRole(root, execute, clone, callbacks...)
}

func (s *CurrentTree) SnapshotNamedRigidShaderDrawRole(
	root int,
	execute func(CurrentShaderParameterRequest) (*CurrentShaderParameterResult, error),
	capture func() ([]*CurrentNamedRigidDrawObservation, *CurrentShaderGlobalObservation, error),
) (*CurrentShaderParameterObservation, error) {
	var callback func() ([]*currentDrawObservation, *CurrentShaderGlobalObservation, CurrentRigidDrawClass, error)
	if capture != nil {
		callback = func() ([]*currentDrawObservation, *CurrentShaderGlobalObservation, CurrentRigidDrawClass, error) {
			rows, globals, err := capture()
			var bases []*currentDrawObservation
			if rows != nil {
				bases = make([]*currentDrawObservation, len(rows))
				for i, row := range rows {
					bases[i] = row.shaderRoleRow()
				}
			}
			return bases, globals, 0, err
		}
	}
	_, observation, err := s.snapshotShaderDrawRole(root, execute, nil, callback)
	return observation, err
}

func (s *CurrentTree) snapshotShaderDrawRole(
	root int,
	execute func(CurrentShaderParameterRequest) (*CurrentShaderParameterResult, error),
	clone func() (*CurrentTree, error),
	capture ...func() ([]*currentDrawObservation, *CurrentShaderGlobalObservation, CurrentRigidDrawClass, error),
) (*CurrentTree, *CurrentShaderParameterObservation, error) {
	if s == nil || !s.valid(root) || execute == nil || len(capture) > 1 ||
		len(capture) == 0 && clone == nil || len(capture) == 1 && capture[0] == nil {
		return nil, nil, unsupportedCurrent("shader role snapshot requires its source, receiver and publication callback")
	}
	if err := s.beginCullShaderRole(root); err != nil {
		return nil, nil, err
	}
	proof := s.beginPublicationClone(false)
	if proof == nil {
		return nil, nil, unsupportedCurrent("shader role snapshot already has an active publication call")
	}
	if len(capture) == 1 {
		proof.capture = &currentShaderRoleCapture{root: root}
		defer proof.capture.close()
	}
	defer func() { proof.capture = nil; s.plotCloneRequest = nil }()
	request := &currentShaderParameterRequestState{tree: s, root: root, request: proof}
	defer request.close()
	result, err := execute(CurrentShaderParameterRequest{state: request})
	if err != nil {
		return nil, nil, err
	}
	if !request.applied || !request.closed || request.result == nil || result != request.result ||
		result.request != proof || result.consumed {
		return nil, nil, unsupportedCurrent("shader role snapshot requires its actual completed parameter reply")
	}
	result.consumed = true
	proof.enabled = true
	if projection := proof.capture; projection != nil {
		projection.active = true
		rows, globals, family, err := capture[0]()
		if err != nil {
			return nil, nil, err
		}
		if family == 0 {
			observation, err := projection.seal(result.entries, rows, globals)
			return nil, observation, err
		}
		switch family {
		case CurrentRigidDrawDefaultSkin, CurrentRigidDrawSkin, CurrentRigidDrawNamed,
			CurrentRigidDrawParticles, CurrentRigidDrawLegacyParticles, CurrentRigidDrawGenerated:

		default:
			return nil, nil, unsupportedCurrent("shader role projection returned an unknown legacy family")
		}
		if clone == nil || rows != nil || globals != nil || projection.globals != nil || projection.clones != 0 {
			return nil, nil, unsupportedCurrent("known legacy role requires its one Clone without a sealed packet or early GLOBAL")
		}
		projection.close()
		proof.capture = nil
	}
	tree, err := clone()
	if err != nil {
		return nil, nil, err
	}
	if proof.clones != 1 || !tree.consumePublicationClone(proof) {
		return nil, nil, unsupportedCurrent("shader role publication requires its single direct CURRENT clone")
	}
	if tree == s || tree.root != s.root || len(tree.nodes) != len(s.nodes) ||
		!tree.valid(root) || !tree.nodes[root].effectSnapshot {
		return nil, nil, unsupportedCurrent("shader role publication did not receive its detached CURRENT tree")
	}
	if err := s.bindCullPublication(root, tree); err != nil {
		return nil, nil, err
	}
	return tree, &CurrentShaderParameterObservation{
		role: tree, root: root, entries: result.entries, sealed: true,
	}, nil
}

func (o *CurrentShaderParameterObservation) ParameterSnapshot(
	pose *Pose, object int, technique *CurrentShaderTechnique, index int,
) (CurrentShaderParameterSnapshot, error) {
	if o == nil || !o.sealed || o.role == nil || pose == nil || pose.current == nil || pose.current.tree != o.role {
		return CurrentShaderParameterSnapshot{}, unsupportedCurrent("parameter observation is absent or belongs to another CURRENT role")
	}
	current := pose.current
	view := CurrentView{Import: current.importIndex, Root: current.root, Space: current.space}
	var cull CurrentCullProjection
	if !current.cull.IsZero() {
		cull = current.cullBound
		item, err := cull.Row(0)
		if err != nil || cull.Len() != 1 || item.Object != object || item.View != view {
			return CurrentShaderParameterSnapshot{}, unsupportedCurrent("parameter observation requires its explicitly bound cull ordinal")
		}
		if err := cull.validateItem(o.role, item); err != nil {
			return CurrentShaderParameterSnapshot{}, err
		}
	}
	if current.root != o.root || !o.role.valid(object) || cull.IsZero() && !o.role.VisibleFrom(o.root, object) ||
		view.Import < 0 || view.Import >= len(o.role.imports) ||
		o.role.nodes[object].currentDrawImport() != o.role.imports[view.Import] ||
		current.singleObject && current.drawObject != object {
		return CurrentShaderParameterSnapshot{}, unsupportedCurrent("parameter observation has a foreign draw occurrence or namespace")
	}
	entry, present := o.entries[currentShaderParameterKey{view: view, object: object, parameter: index, cull: cull}]
	if !present {
		return CurrentShaderParameterSnapshot{}, unsupportedCurrent("parameter descriptor was not captured for this draw occurrence")
	}
	selection, selected, err := o.role.GeometryShaderSelection(object)
	if err != nil {
		return CurrentShaderParameterSnapshot{}, err
	}
	return entry.snapshot(selection, selected, technique)
}

func (entry currentShaderParameterEntry) snapshot(selection CurrentShaderSelection, selected bool, technique *CurrentShaderTechnique) (CurrentShaderParameterSnapshot, error) {
	if !selected || selection != entry.selection || technique == nil || technique != selection.Technique ||
		technique.owner != entry.owner || technique.effect != entry.effect ||
		entry.owner == nil || entry.owner.compiled != entry.effect {
		return CurrentShaderParameterSnapshot{}, unsupportedCurrent("parameter observation lost its selected effect identity")
	}
	shader := selection.Shader
	if !hasCurrentGeometryShaderLifetime(shader) || shader.current.terminal || shader.current.retired ||
		shader.current.namePending || shader.current.derived == nil {
		return CurrentShaderParameterSnapshot{}, unsupportedCurrent("parameter observation reached an unknown or terminal BC owner")
	}
	if err := entry.geometry.Admit(); err != nil {
		return CurrentShaderParameterSnapshot{}, err
	}
	value := entry.value
	value.Words = slices.Clone(value.Words)
	return value, nil
}
