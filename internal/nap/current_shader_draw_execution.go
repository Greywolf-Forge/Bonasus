// SPDX-License-Identifier: MIT
package nap

import "strings"

type CurrentShaderDrawRole struct{ state *currentShaderDrawRoleState }

type currentShaderDrawRoleState struct {
	tree       *CurrentTree
	root       int
	rootNode   *plotCurrentAV
	closed     bool
	walking    bool
	cullWalked bool
	cull       CurrentCullProjection
	cullCall   *currentCullState
	object     int
	reached    *plotCurrentAV
	geometry   *currentGeometryTextureExecutionState
	view       CurrentView
	item       CurrentDrawObject
	parameters *currentShaderParameterRequestState
	material   *currentSourceDrawMaterialState
}

func (s *CurrentTree) WithShaderDrawRole(root int, call func(CurrentShaderDrawRole) error) error {
	return s.withShaderDrawRole(root, nil, call)
}

func (s *CurrentTree) withShaderDrawRole(root int, request *plotCurrentCloneRequest, call func(CurrentShaderDrawRole) error) error {
	if s == nil || !s.valid(root) || call == nil {
		return unsupportedCurrent("shader draw role requires its physical root and synchronous receiver")
	}
	state := &currentShaderDrawRoleState{tree: s, root: root, rootNode: s.nodes[root], object: -1}
	if cull := s.ordinaryCull; cull != nil {
		if !cull.active || !cull.complete || cull.root != root || !cull.roleStarted || cull.roleEntered || cull.published || request == nil || request != s.plotCloneRequest {
			return unsupportedCurrent("ordinary shader role requires its exact single claimed parameter request")
		}
		cull.roleEntered = true
		state.cullCall = cull
	}
	role := CurrentShaderDrawRole{state: state}
	if err := role.check(); err != nil {
		return err
	}
	defer func() {
		state.closed = true
		state.tree, state.rootNode, state.reached = nil, nil, nil
		state.geometry, state.parameters = nil, nil
		state.cull = CurrentCullProjection{}
		state.item = CurrentDrawObject{}
		state.cullCall = nil
	}()
	return call(role)
}

func (r CurrentShaderDrawRole) check() error {
	s := r.state
	if s == nil || s.closed || s.tree == nil || !s.tree.valid(s.root) || s.tree.nodes[s.root] != s.rootNode {
		return unsupportedCurrent("shader draw role is absent, closed or no longer in its exact tree")
	}
	if s.cullCall != s.tree.ordinaryCull || s.cullCall != nil && (!s.cullCall.active || s.cullCall.root != s.root || s.cullCall.published) {
		return unsupportedCurrent("shader draw role lost its exact ordinary cull call")
	}
	if s.material != nil {
		if err := (CurrentSourceDrawMaterial{state: s.material}).check(); err != nil {
			return err
		}
	}
	life, err := currentAVLifetimeOf(s.rootNode)
	if err != nil {
		return err
	}
	if life.terminal {
		return unsupportedCurrent("shader draw role reached a terminal root")
	}
	return nil
}

func (e CurrentSourceDrawMaterial) WithGeometryTextureExecution(call func(CurrentGeometryTextureExecution) error) error {
	if err := e.beginCapture(); err != nil {
		return err
	}
	m := e.state
	if m.direct || m.cull == nil || m.item.Particle || m.item.LegacyParticle {
		return e.fail(unsupportedCurrent("named material requires a reached Cull Geometry"))
	}
	state := &currentShaderDrawRoleState{
		tree: m.tree, root: m.cull.root, rootNode: m.tree.nodes[m.cull.root], cullCall: m.cull,
		walking: true, reached: m.node, object: m.item.Object, view: m.item.View,
		item: m.item, cull: m.item.cull, material: m,
	}
	defer func() { *state = currentShaderDrawRoleState{closed: true} }()
	role := CurrentShaderDrawRole{state: state}
	if err := role.WithGeometryTextureExecution(m.item.Object, call); err != nil {
		return e.fail(err)
	}
	return e.fail(e.check())
}

func (r CurrentShaderDrawRole) VisitDrawObjects(visit func(CurrentDrawObject) error) error {
	if err := r.check(); err != nil {
		return err
	}
	s := r.state
	ordinary := r.ordinaryCapture()
	if visit == nil || s.walking {
		err := unsupportedCurrent("shader draw role requires one non-nested draw walk")
		if ordinary != nil {
			return ordinary.fail(err)
		}
		return err
	}
	s.walking = true
	defer func() {
		s.walking, s.object, s.reached = false, -1, nil
	}()
	visitOne := func(item CurrentDrawObject) error {
		if err := r.check(); err != nil {
			return err
		}
		if !item.cull.IsZero() {
			if err := item.cull.validateItem(s.tree, item); err != nil {
				return err
			}
		}
		s.object, s.reached, s.view = item.Object, s.tree.nodes[item.Object], item.View
		s.cull, s.item = item.cull, item
		defer func() {
			s.object, s.reached, s.view, s.cull = -1, nil, CurrentView{}, CurrentCullProjection{}
			s.item = CurrentDrawObject{}
		}()
		if err := visit(item); err != nil {
			return err
		}
		if err := r.check(); err != nil {
			return err
		}
		if ordinary != nil {
			if err := ordinary.captureItem(s.tree, item); err != nil {
				return err
			}
			return r.check()
		}
		return nil
	}
	if call := s.tree.ordinaryCull; call != nil {
		if s.cullWalked {
			err := unsupportedCurrent("ordinary shader role already consumed its cull output")
			if ordinary != nil {
				return ordinary.fail(err)
			}
			return err
		}
		s.cullWalked = true
		projection := call.projection
		if ordinary != nil {
			return ordinary.walk(projection, visitOne)
		}
		for index := 0; index < projection.Len(); index++ {
			item, err := projection.Row(index)
			if err != nil {
				return err
			}
			if err := visitOne(item); err != nil {
				return err
			}
		}
		return nil
	}
	return s.tree.VisitCurrentDrawObjects(s.root, visitOne)
}

type CurrentGeometryTextureExecution struct {
	state *currentGeometryTextureExecutionState
}

type currentGeometryTextureExecutionState struct {
	role      *currentShaderDrawRoleState
	node      *plotCurrentAV
	geometry  *currentGeometryLifetime
	acSlot    *currentPropertyStateSlot
	ac        *currentPropertyState
	bc        *CurrentGeometryShader
	shader    *currentShaderState
	selection CurrentShaderSelection
	closed    bool
}

func (r CurrentShaderDrawRole) WithGeometryTextureExecution(object int, call func(CurrentGeometryTextureExecution) error) error {
	if err := r.check(); err != nil {
		return err
	}
	s := r.state
	ordinary := r.ordinaryCapture()
	if ordinary != nil && ordinary.active {
		return unsupportedCurrent("ordinary pure capture cannot reopen its completed FX execution borrow")
	}
	if call == nil || !s.walking || s.geometry != nil || object != s.object || s.reached == nil {
		return unsupportedCurrent("geometry texture execution requires the currently reached draw object")
	}
	node := s.reached

	particle := ordinary != nil && s.item.Particle != s.item.LegacyParticle &&
		(s.item.Particle && node.particle() || s.item.LegacyParticle && node.legacyParticle())
	if node.geometry == nil || !isShaderGeometry(node.record) && !particle {
		return unsupportedCurrent("geometry texture execution requires its physical Geometry")
	}
	state := &currentGeometryTextureExecutionState{
		role: s, node: node, geometry: node.geometry,
		acSlot: node.geometryProperties, bc: node.shader, shader: s.tree.shaders[node.shader],
	}

	if state.acSlot != nil {
		state.ac = state.acSlot.value
	}
	if state.shader != nil && state.shader.technique != nil {
		state.selection = state.shader.selection()
	}
	execution := CurrentGeometryTextureExecution{state: state}
	s.geometry = state
	defer func() {
		state.closed = true
		state.role, state.node, state.geometry = nil, nil, nil
		state.acSlot, state.ac, state.bc, state.shader = nil, nil, nil, nil
		state.selection = CurrentShaderSelection{}
		s.geometry = nil
	}()
	if err := execution.check(); err != nil {
		return err
	}
	return call(execution)
}

func (e CurrentGeometryTextureExecution) check() error {
	s := e.state
	if s == nil || s.closed || s.role == nil {
		return unsupportedCurrent("geometry texture execution is absent or closed")
	}
	if err := (CurrentShaderDrawRole{state: s.role}).check(); err != nil {
		return err
	}
	r, n := s.role, s.node
	if !r.walking || r.geometry != s || r.reached != n || !r.tree.valid(r.object) || r.tree.nodes[r.object] != n {
		return unsupportedCurrent("geometry texture execution lost its reached occurrence")
	}
	life, err := currentAVLifetimeOf(n)
	if err != nil {
		return err
	}
	if life.terminal || n.geometry != s.geometry {
		return unsupportedCurrent("geometry texture execution reached a terminal or replaced Geometry")
	}
	return nil
}

func (e CurrentGeometryTextureExecution) Selection() (selection CurrentShaderSelection, selected bool, err error) {
	if err = e.check(); err != nil {
		return
	}
	s := e.state
	shader := s.bc
	if s.node.shader != shader {
		return selection, false, unsupportedCurrent("geometry texture execution lost its physical BC")
	}
	if shader == nil {
		return selection, false, nil
	}
	if !hasCurrentGeometryShaderLifetime(shader) || shader.current.terminal || shader.current.retired || shader.current.namePending {
		return selection, false, unsupportedCurrent("geometry texture execution has unknown or terminal BC storage")
	}
	if shader.descriptor {
		return selection, false, nil
	}
	if shader.current.derived != s.shader || s.role.tree.shaders[shader] != s.shader ||
		s.shader == nil || s.shader.factory == nil || s.shader.factory.assignment != nil ||
		s.shader.technique == nil || s.shader.selection() != s.selection {
		return selection, false, unsupportedCurrent("geometry texture execution lost its selected physical BC")
	}
	return s.selection, true, nil
}

func (e CurrentGeometryTextureExecution) ShaderName() (string, bool, error) {
	if _, _, err := e.Selection(); err != nil {
		return "", false, err
	}
	if e.state.bc == nil {
		return "", false, nil
	}
	return strings.Clone(e.state.bc.name), e.state.bc.namePresent, nil
}

func (e CurrentGeometryTextureExecution) GetDecalTextureMatrix() (matrix NIFMatrix3Raw, present bool, err error) {
	_, selected, selectionErr := e.Selection()
	if selectionErr != nil {
		return matrix, false, selectionErr
	}
	if !selected {
		return matrix, false, unsupportedCurrent("DECAL Get requires its reached selected BC")
	}
	state, err := e.readPropertyState("DECAL Get")
	if err != nil {
		return matrix, false, err
	}
	slot := &state.slots[8]
	if slot.pendingRetain {
		return matrix, false, unsupportedCurrent("DECAL Texturing slot has a pending physical retain")
	}
	ref := slot.ref
	property := ref.physicalProperty()
	if property == nil {
		if ref.present() || ref.texturingPointer != nil {
			return matrix, false, unsupportedCurrent("DECAL Texturing slot is unknown, not NULL")
		}
		return matrix, false, nil
	}
	texturing := property.texturing
	if property.kind != "NiTexturingProperty" || property.terminal || property.retired ||
		texturing == nil || texturing.current != property {
		return matrix, false, unsupportedCurrent("DECAL requires its live physical Texturing owner")
	}
	if property.mapReplacement != nil || property.pendingMap != nil {
		return matrix, false, unsupportedCurrent("DECAL Texturing has an unfinished Map operation")
	}
	const decal = 6
	if property.normalFreed || int(property.normalCapacity) <= decal ||
		int(property.normalHighWater) <= decal || len(texturing.Textures) <= decal {
		return matrix, false, unsupportedCurrent("DECAL Map6 storage is unknown, not NULL")
	}
	mapping := &texturing.Textures[decal]
	m := mapping.currentMap
	if m == nil {
		if mapping.Enabled || mapping.HasTransform || mapping.sourceObserved || mapping.currentSource != nil {
			return matrix, false, unsupportedCurrent("DECAL Map6 is not a known physical NULL")
		}
		return matrix, false, nil
	}
	if !mapping.Enabled || m.terminal || m.retired || m.incomingFor != nil ||
		m.property != property || m.propertySlot != decal || m.shaderSlot || m.kind != 0 {
		return matrix, false, unsupportedCurrent("DECAL Map6 lost its live ordinary physical slot")
	}
	if !mapping.HasTransform {
		return matrix, false, nil
	}
	if mapping.Transform.current.owner != m {
		return matrix, false, unsupportedCurrent("DECAL transform does not belong to the physical Map6")
	}
	matrix, err = mapping.Transform.GetCurrentTextureMatrix()
	return matrix, true, err
}
