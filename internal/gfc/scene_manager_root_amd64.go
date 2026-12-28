// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/nap"
)

func newSceneManagerRoot(tree *nap.CurrentTree, process *ffontProcess, renderer FFontRendererSource) (*ffontCompanionBase, error) {
	base := &ffontCompanionBase{}
	name := &ffontBaseNameArgument{kind: ffontBaseNameLiteral, literal: "FullScreen"}
	if err := base.initializeWithName(tree, process, renderer, name); err != nil {
		return base, err
	}

	return base, base.av.BindFxWidgetTerminal(base)
}

func (b *ffontCompanionBase) FinishFxWidgetRelease(av nap.CurrentAVReference) error {
	if b == nil || av.IsNull() || av != b.av {
		return errors.New("base FxWidget terminal received a different physical AV")
	}
	return b.destroy()
}
