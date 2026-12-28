// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *CurrentTree) NewBillboardNode(name string) (int, error) {
	if s == nil {
		return -1, errors.New("generated Billboard requires its CURRENT namespace")
	}
	if s.observation {
		return -1, unsupportedCurrent("generated Billboard requires a live namespace")
	}
	return s.newNodeWithCapacity(name, 0, true), nil
}

func (s *CurrentTree) MaskBillboardMode(object int, keep, set uint16) error {
	ref, err := s.AVReference(object)
	if err != nil {
		return err
	}
	n := ref.node
	life, err := currentAVLifetimeOf(n)
	if err != nil {
		return err
	}
	if life.terminal || n.record.Type != "NiBillboardNode" || !n.billboard.modeKnown {
		return unsupportedCurrent("Billboard mode write requires its live physical D0")
	}
	n.billboard.mode = (n.billboard.mode & keep) | set
	return nil
}
