// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/lsystem"
	"errors"
)

func (s *CurrentTree) UpdateNodeModelBound(id int) error {
	if s == nil || !s.valid(id) {
		return errors.New("model-bound visit has no physical AV")
	}
	n := s.nodes[id]
	if n.record == nil {
		return errors.New("model-bound visit has no physical type")
	}
	if n.shape != nil && n.record.Type == "NiTriShape" {
		return nil
	}
	if !currentPlainNodeBody(n.record.Type) {
		return unsupportedCurrent("model-bound virtual+40 for %s is not qualified", n.record.Type)
	}
	for slot := 0; slot < len(n.children); slot++ {
		if child := n.children[slot]; child >= 0 {
			if err := s.UpdateNodeModelBound(child); err != nil {
				return err
			}
		}
	}
	inverse, err := lsystem.InverseInstanceTransform(n.world, lsystem.DefinitionPrecision24)
	if err != nil {
		return err
	}
	bound, err := lsystem.TransformSceneBound(n.bound, inverse, lsystem.DefinitionPrecision24)
	if err != nil {
		return err
	}
	n.localNodeBound = bound
	return nil
}
