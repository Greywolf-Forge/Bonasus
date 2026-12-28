// SPDX-License-Identifier: MIT
package nap

func (s *currentSourceStream) registerSaveObjectNETMembers(extras *currentExtraList, controller **currentTimeController, checkHeader, checkArray func() error) error {
	for i := 0; ; i++ {
		if err := checkArray(); err != nil {
			return err
		}
		if i >= len(extras.slots) {
			break
		}
		e := extras.slots[i]
		if e == nil {
			continue
		}
		streamable, err := currentSourceExtraStreamable(e)
		if err != nil {
			return err
		}
		if streamable {
			if _, err := s.registerSaveObject(currentSourceRootReference{extra: e}); err != nil {
				return err
			}
		}
	}
	if err := checkHeader(); err != nil {
		return err
	}
	if controller := *controller; controller != nil {
		_, err := s.registerSaveObject(currentSourceRootReference{controller: controller})
		return err
	}
	return nil
}

func (s *currentSourceStream) saveObjectNETMembers(extras *currentExtraList, controller **currentTimeController, checkHeader, checkArray func() error) error {
	count := uint32(0)
	for i := 0; ; i++ {
		if err := checkArray(); err != nil {
			return err
		}
		if i >= len(extras.slots) {
			break
		}
		streamable, err := currentSourceExtraStreamable(extras.slots[i])
		if err != nil {
			return err
		}
		if streamable {
			count++
		}
	}
	if err := s.saveU32(count); err != nil {
		return err
	}
	for i := 0; ; i++ {
		if err := checkArray(); err != nil {
			return err
		}
		if i >= len(extras.slots) {
			break
		}
		e := extras.slots[i]
		streamable, err := currentSourceExtraStreamable(e)
		if err != nil {
			return err
		}
		if streamable {
			if err := s.saveLink(currentSourceRootReference{extra: e}); err != nil {
				return err
			}
		}
	}
	if err := checkHeader(); err != nil {
		return err
	}
	first, err := currentSourceFirstStreamableController(*controller)
	if err != nil {
		return err
	}
	return s.saveLink(currentSourceRootReference{controller: first})
}
