// SPDX-License-Identifier: MIT
package terrain

import (
	"bonasusx5/internal/nap"
	"errors"
)

func (s *PlotCurrentBuilder) SelectFrozen(frozen bool) error {
	if s == nil || !s.constructed || s.resetting || s.retiring || s.pending != nil {
		return errors.New("Plot frozen selection has no live physical builder")
	}
	selectRef := func(ref nap.CurrentAVReference) error {
		if ref.IsNull() {
			return nil
		}
		tree, object, err := ref.Resolve()
		if err != nil {
			return err
		}
		if tree != s.tree {
			return errors.New("Plot frozen field belongs to another physical BODY")
		}
		return tree.SelectFrozen(object, frozen)
	}
	if err := selectRef(s.bonusSwitch); err != nil {
		return err
	}
	return selectRef(s.improvementSwitch)
}
