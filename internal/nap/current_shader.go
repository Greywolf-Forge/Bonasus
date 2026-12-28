// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"strings"
)

type CurrentGeometryShader struct {
	name           string
	implementation uint32
	namePresent    bool
	descriptor     bool
	current        *currentGeometryShaderLifetime
}

type CurrentShaderDescriptor struct {
	Name           string
	Implementation uint32
	NamePresent    bool
}

func (s *CurrentGeometryShader) Descriptor() (CurrentShaderDescriptor, bool) {
	if s == nil || !s.descriptor || s.current != nil && s.current.namePending {
		return CurrentShaderDescriptor{}, false
	}
	return CurrentShaderDescriptor{Name: s.name, Implementation: s.implementation, NamePresent: s.namePresent}, true
}

func (s *CurrentTree) GeometryShader(object int) (*CurrentGeometryShader, error) {
	if s == nil || !s.valid(object) || s.nodes[object].replaced || !isShaderGeometry(s.nodes[object].record) {
		return nil, errors.New("CURRENT shader target is not Geometry")
	}
	return s.nodes[object].shader, nil
}

func (s *RestShape) CurrentShader() *CurrentGeometryShader { return s.currentShader }

func isShaderGeometry(r *NIFRecordRange) bool {
	return r != nil && (r.Type == "NiTriShape" || r.Type == "NiTriStrips")
}

func shaderCString(name string) string {
	if end := strings.IndexByte(name, 0); end >= 0 {
		return name[:end]
	}
	return name
}

func loadGeometryShader(r *NIFRecordRange) *CurrentGeometryShader {
	if !isShaderGeometry(r) || !r.ShaderPresent {
		return nil
	}
	return &CurrentGeometryShader{
		name: strings.Clone(shaderCString(r.Shader)), namePresent: len(r.Shader) != 0,
		implementation: uint32(r.MaterialExtra), descriptor: true,
	}
}

func cloneNativeGeometryShader(sourceTree, targetTree *CurrentTree, sourceID, targetID int) error {
	source, target := sourceTree.nodes[sourceID], targetTree.nodes[targetID]
	if source.shader == nil {
		return nil
	}
	if !source.shader.descriptor {
		state, err := sourceTree.currentShaderState(source.shader)
		if err != nil {
			return err
		}
		if state.factory == nil {
			return unsupportedCurrent("geometry shader copy requires a factory")
		}
		_, err = state.factory.assign(targetTree, targetID, state.identity.name, state.implementation)
		return err
	}
	if target.geometry != nil {
		shader := newCurrentBaseGeometryShader()
		name, err := source.shader.rawNameForSource()
		if err != nil {
			return err
		}
		if err := shader.setRawName(name); err != nil {
			return err
		}
		implementation, err := source.shader.implementationForSource()
		if err != nil {
			return err
		}
		shader.implementation = implementation
		return setCurrentGeometryShader(target, shader)
	}
	name := shaderCString(source.shader.name)
	shader := &CurrentGeometryShader{
		name: strings.Clone(name), namePresent: name != "",
		implementation: source.shader.implementation, descriptor: true,
	}
	target.shader = shader
	return nil
}
