// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *CurrentTree) GeometryShaderSelection(object int) (CurrentShaderSelection, bool, error) {
	shader, err := s.GeometryShader(object)
	if err != nil {
		return CurrentShaderSelection{}, false, err
	}
	if shader == nil || shader.descriptor {
		return CurrentShaderSelection{}, false, nil
	}
	state, err := s.currentShaderState(shader)
	if err != nil {
		return CurrentShaderSelection{}, false, err
	}
	return state.selection(), true, nil
}

func (s *RestShape) CurrentShaderSelection() (CurrentShaderSelection, bool) {
	if s == nil || s.currentShaderState == nil {
		return CurrentShaderSelection{}, false
	}
	return s.currentShaderState.selection(), true
}

func (s *CurrentTree) currentShaderState(shader *CurrentGeometryShader) (*currentShaderState, error) {
	state := s.shaders[shader]
	if shader == nil || shader.descriptor || state == nil || state.identity != shader {
		return nil, unsupportedCurrent("derived Geometry shader has no physical state in this CURRENT bank")
	}
	return state, nil
}
func (s *CurrentTree) currentSkinShaderReceiver(shader *CurrentGeometryShader) (SkinShaderReceiver, error) {
	if shader == nil || shader.descriptor {
		return nil, nil
	}
	return s.currentShaderState(shader)
}

func (out *CurrentTree) snapshotCurrentShaders(source *CurrentTree) {
	if len(source.shaders) == 0 {
		return
	}
	out.shaders = make(map[*CurrentGeometryShader]*currentShaderState, len(source.shaders))
	for identity, state := range source.shaders {
		out.shaders[identity] = snapshotCurrentShaderState(state)
	}
}

func snapshotCurrentShaderState(state *currentShaderState) *currentShaderState {
	copy := *state
	return &copy
}

func (dst *CurrentTree) checkAdoptCurrentShaders(source *CurrentTree) error {
	for identity, state := range source.shaders {
		if current := dst.shaders[identity]; current != nil && current != state {
			return unsupportedCurrent("CURRENT transfer mixes independent snapshots of one Geometry shader identity")
		}
	}
	return nil
}
func (dst *CurrentTree) adoptCurrentShaders(source *CurrentTree) {
	if len(source.shaders) != 0 {
		if dst.shaders == nil {
			dst.shaders = make(map[*CurrentGeometryShader]*currentShaderState)
		}
		for identity, state := range source.shaders {
			dst.shaders[identity] = state
		}
	}
	source.shaders = nil
}

func (f *currentShaderFactory) assign(tree *CurrentTree, object int, name string, request uint32) (bool, error) {
	if f == nil || tree == nil || !tree.valid(object) || !isShaderGeometry(tree.nodes[object].record) {
		return false, nil
	}
	frame, err := f.beginGeometryAssignment(tree, object, name, request)
	if err != nil || frame == nil {
		return false, err
	}
	shader := frame.shader
	if frame.phase == currentShaderAssignInitialize {
		initialized, err := shader.initialize()
		if err != nil {
			return false, err
		}
		if !initialized {
			return false, f.finishGeometryAssignment()
		}
		frame.phase = currentShaderAssignSetup
	}
	if frame.phase == currentShaderAssignSetup {
		setup, err := shader.setup(tree, object)
		if err != nil {
			return false, err
		}
		if !setup {
			return false, f.finishGeometryAssignment()
		}
		frame.phase = currentShaderAssignBC
	}
	if frame.phase == currentShaderAssignBC {
		if existing := tree.shaders[shader.identity]; existing != nil && existing != shader {
			return false, unsupportedCurrent("Geometry assignment would mix a frozen shader bank with the live factory")
		}
		if frame.node.geometry != nil {
			if err := setCurrentGeometryShader(frame.node, shader.identity); err != nil {
				return false, err
			}
		} else {
			frame.node.shader = shader.identity
		}
		if tree.shaders == nil {
			tree.shaders = make(map[*CurrentGeometryShader]*currentShaderState)
		}
		tree.shaders[shader.identity] = shader
		frame.phase = currentShaderAssignRelease
	}
	if err := f.finishGeometryAssignment(); err != nil {
		return false, err
	}
	return true, nil
}

func (a *CurrentAssets) postLinkGeometryShaderRecord(origin *CurrentImport, record int, descriptor *CurrentGeometryShader) error {
	if a == nil || origin == nil || origin.tree == nil || descriptor == nil || !descriptor.descriptor {
		return errors.New("shader PostLink requires its physical SOURCE descriptor")
	}

	if a.geometry == nil {
		return nil
	}
	if err := a.InitializeShaderFactory(); err != nil {
		return err
	}
	objects := origin.records[record]
	if len(objects) != 1 {
		return unsupportedCurrent("Geometry PostLink #%d requires its physical detached/repeated AV receiver", record)
	}
	object := objects[0]
	if origin.tree.nodes[object].shader != descriptor {
		return errors.New("SOURCE Geometry PostLink lost its loaded base descriptor")
	}

	assigned, err := a.shaderFactory.assign(origin.tree, object, descriptor.name, descriptor.implementation)
	if err != nil || assigned {
		return err
	}
	return origin.tree.dropUnresolvedShader(object, descriptor)
}

func (s *CurrentTree) dropUnresolvedShader(object int, descriptor *CurrentGeometryShader) error {
	node := s.nodes[object]
	if node.shader != descriptor || !descriptor.descriptor {
		return nil
	}
	if err := setCurrentGeometryShader(node, nil); err != nil {
		return err
	}
	if node.shape != nil {
		node.shape.Shader = ""
	}
	return nil
}
