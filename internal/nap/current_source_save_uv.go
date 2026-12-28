// SPDX-License-Identifier: MIT
package nap

func currentSourceUVController(c *currentTimeController) (*currentUVController, error) {
	if err := currentSourceControllerRead(c); err != nil {
		return nil, err
	}
	if c.life.kind != "NiUVController" || c.uv == nil {
		return nil, unsupportedCurrent("SOURCE UV controller field lacks its physical suffix")
	}
	return c.uv, nil
}

func (s *currentSourceStream) saveUVController(c *currentTimeController) error {
	if err := s.saveTimeController(c); err != nil {
		return err
	}
	u, err := currentSourceUVController(c)
	if err != nil {
		return err
	}
	if err := s.saveU16(u.textureSet); err != nil {
		return err
	}
	u, err = currentSourceUVController(c)
	if err != nil {
		return err
	}
	return s.saveLink(currentSourceRootReference{uvData: u.data})
}

func currentSourceUVSaveGroup(d *currentUVData, index int) (*currentUVKeys, error) {
	if d == nil || d.life.kind != "NiUVData" || d.life.snapshot || d.life.terminal || d.life.retired {
		return nil, unsupportedCurrent("SOURCE UV Data Save header read lacks its live physical receiver")
	}
	return &d.groups[index], nil
}

func (s *currentSourceStream) saveUVData(d *currentUVData) error {
	for index := 0; index < 4; index++ {
		group, err := currentSourceUVSaveGroup(d, index)
		if err != nil {
			return err
		}
		if err := s.saveU32(group.count); err != nil {
			return err
		}
		group, err = currentSourceUVSaveGroup(d, index)
		if err != nil {
			return err
		}
		if group.count == 0 {
			continue
		}
		if err := s.saveU32(group.mode); err != nil {
			return err
		}
		group, err = currentSourceUVSaveGroup(d, index)
		if err != nil {
			return err
		}
		count, buffer, mode := group.count, group.buffer, group.mode
		frame := currentSourceKeySaveFrame{
			count: int(count), mode: mode, present: buffer != nil, freed: group.freed,
		}
		if buffer != nil {
			frame.keys = buffer.Keys
		}

		if err := s.saveFloatKeys(frame); err != nil {
			return err
		}
	}

	return nil
}
