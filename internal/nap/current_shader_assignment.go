// SPDX-License-Identifier: MIT
package nap

type currentShaderAssignPhase uint8

const (
	currentShaderAssignInitialize currentShaderAssignPhase = iota
	currentShaderAssignSetup
	currentShaderAssignBC
	currentShaderAssignRelease
)

type currentShaderAssignment struct {
	tree    *CurrentTree
	node    *plotCurrentAV
	shader  *currentShaderState
	name    string
	request uint32
	phase   currentShaderAssignPhase
}

func (d *currentShaderImplementation) setShader(shader *currentShaderState) error {
	if d.shader == shader {
		return nil
	}
	if shader != nil && !hasCurrentGeometryShaderLifetime(shader.identity) {
		return unsupportedCurrent("shader implementation slot lacks its physical derived constructor")
	}
	if d.shader != nil {
		if err := releaseCurrentGeometryShader(d.shader.identity); err != nil {
			return err
		}
	}
	d.shader = shader
	if shader != nil {
		return retainCurrentGeometryShader(shader.identity)
	}
	return nil
}

func (f *currentShaderFactory) beginGeometryAssignment(tree *CurrentTree, object int, name string, request uint32) (*currentShaderAssignment, error) {
	node := tree.nodes[object]
	name = shaderCString(name)
	if frame := f.assignment; frame != nil {
		if frame.tree != tree || frame.node != node || frame.name != name || frame.request != request {
			return nil, unsupportedCurrent("shader factory still owns another unfinished Geometry assignment")
		}
		return frame, nil
	}
	shader, err := f.get(name, request)
	if err != nil || shader == nil {
		return nil, err
	}
	if request == ^uint32(0) {
		shader.defaultRequested = true
	}
	if err := retainCurrentGeometryShader(shader.identity); err != nil {
		return nil, err
	}
	frame := &currentShaderAssignment{tree: tree, node: node, shader: shader, name: name, request: request}
	f.assignment = frame
	return frame, nil
}

func (f *currentShaderFactory) finishGeometryAssignment() error {
	if f == nil || f.assignment == nil {
		return nil
	}
	if err := releaseCurrentGeometryShader(f.assignment.shader.identity); err != nil {
		return err
	}
	f.assignment = nil
	return nil
}

func (f *currentShaderFactory) abandonGeometryAssignment(node *plotCurrentAV) error {
	if f == nil || f.assignment == nil || f.assignment.node != node {
		return nil
	}
	return f.finishGeometryAssignment()
}
