// SPDX-License-Identifier: MIT
package nap

func currentSourceGeometryObject(n *plotCurrentAV) (*currentGeometryLifetime, error) {
	life, err := currentAVLifetimeOf(n)
	if err != nil {
		return nil, err
	}
	if life.terminal || n.effectSnapshot || n.geometry == nil {
		return nil, unsupportedCurrent("SOURCE Geometry fields require a live physical constructor")
	}
	return n.geometry, nil
}

func (s *currentSourceStream) registerSaveGeometryObject(n *plotCurrentAV) error {
	if err := s.registerSaveAVObject(n); err != nil {
		return err
	}
	fields, err := currentSourceGeometryObject(n)
	if err != nil {
		return err
	}
	if _, err := s.registerSaveObject(currentSourceRootReference{geometryData: fields.data}); err != nil {
		return err
	}
	fields, err = currentSourceGeometryObject(n)
	if err != nil {
		return err
	}
	if fields.skin != nil {

		if _, err := s.registerSaveObject(currentSourceRootReference{skin: fields.skin}); err != nil {
			return err
		}
	}
	return nil
}

func (s *currentSourceStream) saveGeometryObject(n *plotCurrentAV) error {
	if err := s.saveAVObject(n); err != nil {
		return err
	}
	fields, err := currentSourceGeometryObject(n)
	if err != nil {
		return err
	}
	if err := s.saveLink(currentSourceRootReference{geometryData: fields.data}); err != nil {
		return err
	}
	fields, err = currentSourceGeometryObject(n)
	if err != nil {
		return err
	}
	if err := s.saveLink(currentSourceRootReference{skin: fields.skin}); err != nil {
		return err
	}
	if _, err := currentSourceGeometryObject(n); err != nil {
		return err
	}
	present := byte(0)
	if n.shader != nil {
		name, err := n.shader.rawNameForSource()
		if err != nil {
			return err
		}
		if name != nil {
			present = 1
		}
	}
	if err := s.saveByte(present); err != nil {
		return err
	}
	if present == 0 {
		return nil
	}
	if _, err := currentSourceGeometryObject(n); err != nil {
		return err
	}
	return s.saveGeometryShader(n.shader)
}

func (s *currentSourceStream) saveGeometryShader(shader *CurrentGeometryShader) error {
	name, err := shader.rawNameForSource()
	if err != nil {
		return err
	}
	if err := s.saveRawCString(name); err != nil {
		return err
	}
	implementation, err := shader.implementationForSource()
	if err != nil {
		return err
	}
	return s.saveU32(implementation)
}
