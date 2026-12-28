// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentShaderState struct {
	identity                                                  *CurrentGeometryShader
	factory                                                   *currentShaderFactory
	technique                                                 *CurrentShaderTechnique
	implementation, authoredImplementation                    uint32
	initialized, defaultRequested, softwareRequested, hasTime bool
	palette                                                   CurrentShaderPalette
	declaration                                               *CurrentShaderDeclaration
}

type CurrentShaderSelection struct {
	Shader                            *CurrentGeometryShader
	Technique                         *CurrentShaderTechnique
	Implementation                    uint32
	AuthoredImplementation            uint32
	Initialized                       bool
	DefaultRequested                  bool
	UsesRenderState                   bool
	UsesLightState                    bool
	SoftwareVertexProcessingRequested bool
	Palette                           CurrentShaderPalette
	Declaration                       *CurrentShaderDeclaration
}

func (s *currentShaderState) selection() CurrentShaderSelection {
	return CurrentShaderSelection{
		Shader: s.identity, Technique: s.technique, Implementation: s.implementation,
		AuthoredImplementation: s.authoredImplementation, Initialized: s.initialized,
		DefaultRequested: s.defaultRequested, UsesRenderState: s.technique.description.usesRenderState,
		UsesLightState:                    s.technique.description.usesLightState,
		SoftwareVertexProcessingRequested: s.softwareRequested,
		Palette:                           s.palette, Declaration: s.declaration,
	}
}

func currentShaderAllVertexPrograms(t *CurrentShaderTechnique) (bool, error) {
	if t == nil {
		return false, errors.New("CURRENT derived shader has no actual technique")
	}
	for _, pass := range t.passPrograms {
		if pass.vertexError != nil {
			return false, pass.vertexError
		}
		if pass.vertex == nil {
			return false, nil
		}
	}
	return true, nil
}
func (s *currentShaderState) AllPassesHaveVertexShader() (bool, error) {
	if s == nil {
		return false, errors.New("NULL CURRENT shader state")
	}
	return currentShaderAllVertexPrograms(s.technique)
}

func (s CurrentShaderSelection) AllPassesHaveVertexShader() (bool, error) {
	return currentShaderAllVertexPrograms(s.Technique)
}
func (s CurrentShaderSelection) VertexDeclaration() (SkinVertexDeclarationReceiver, error) {
	if s.Declaration == nil {
		return nil, nil
	}
	return s.Declaration, nil
}
func (s *currentShaderState) VertexDeclaration() (SkinVertexDeclarationReceiver, error) {
	if s.declaration == nil {
		return nil, nil
	}
	return s.declaration, nil
}

func (s *currentShaderState) initialize() (bool, error) {
	if s.initialized {
		return true, nil
	}
	s.initialized = true
	if !s.identity.namePresent || s.identity.name == "" {
		return false, nil
	}
	if s.technique == nil || s.technique.effect == nil {
		return false, nil
	}
	return true, s.ensureDeclaration()
}

func (s *currentShaderState) ensureDeclaration() error {
	if s.declaration != nil {
		return nil
	}

	var backend CurrentShaderDeclarationBackend
	if s.factory != nil {
		backend = s.factory.backend
	}
	declaration, err := currentTechniqueDeclaration(s.technique, s.softwareRequested, backend)
	if err != nil {
		return err
	}
	s.declaration = declaration
	return nil
}

func (s *currentShaderState) setup(tree *CurrentTree, object int) (bool, error) {
	if tree == nil || !tree.valid(object) {
		return false, nil
	}
	if s.hasTime {
		return false, unsupportedCurrent("derived geometry shader has no time controller")
	}
	if err := s.ensureDeclaration(); err != nil {
		return false, err
	}

	n := tree.nodes[object]
	if n.extras.issue != "" {
		return false, unsupportedCurrent("%s", n.extras.issue)
	}
	for index, e := range n.extras.slots {
		if e.name == "__NDL_SCMData" {
			if err := n.extras.removeAt(index); err != nil {
				return false, err
			}
			break
		}
	}
	return true, nil
}
