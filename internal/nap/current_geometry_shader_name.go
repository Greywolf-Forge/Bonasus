// SPDX-License-Identifier: MIT
package nap

import "math"

func (s *CurrentGeometryShader) sourceFieldsLive() error {
	if !hasCurrentGeometryShaderLifetime(s) || s.current.terminal || s.current.retired {
		return unsupportedCurrent("SOURCE NiShader fields require the live physical receiver")
	}
	return nil
}

func (s *CurrentGeometryShader) rawNameForSource() (*currentRawCString, error) {
	if err := s.sourceFieldsLive(); err != nil {
		return nil, err
	}
	return s.current.rawName, nil
}

func (s *CurrentGeometryShader) implementationForSource() (uint32, error) {
	if err := s.sourceFieldsLive(); err != nil {
		return 0, err
	}
	if s.current.derived != nil {
		return s.current.derived.implementation, nil
	}
	return s.implementation, nil
}

type currentGeometryShaderNameLocation struct{ shader *CurrentGeometryShader }

func (p currentGeometryShaderNameLocation) read() (*currentRawCString, error) {
	return p.shader.rawNameForSource()
}
func (p currentGeometryShaderNameLocation) write(value *currentRawCString) error {
	if err := p.shader.sourceFieldsLive(); err != nil {
		return err
	}
	p.shader.current.rawName = value
	return nil
}

func (s *CurrentGeometryShader) observeRawName(pending bool) {
	p := s.current.rawName
	name := ""
	if p != nil && !p.freed {
		name = shaderCString(string(p.known))
	}
	s.name, s.namePresent, s.current.namePending = name, p != nil, pending
}

func (s *CurrentGeometryShader) setRawName(src *currentRawCString) error {
	if err := s.sourceFieldsLive(); err != nil {
		return err
	}
	err := setCurrentRawCString(&s.current.rawName, src)
	s.observeRawName(err != nil)
	return err
}

func (s *CurrentGeometryShader) generatedRawName(value string) error {
	value = shaderCString(value)
	if uint64(len(value)) >= math.MaxUint32 {
		return unsupportedCurrent("shader name exceeds its physical DWORD allocation")
	}
	temporary := newCurrentRawCString(uint32(len(value)) + 1)
	if err := temporary.writePrefix([]byte(value)); err != nil {
		return err
	}
	if err := temporary.storeNUL(uint32(len(value))); err != nil {
		return err
	}
	if err := s.setRawName(temporary); err != nil {
		return err
	}
	return temporary.release()
}
