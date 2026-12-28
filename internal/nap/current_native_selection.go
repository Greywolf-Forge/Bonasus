// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentNativeSelectionBinding interface {
	BindNativeSelection(source *CurrentImport, selectedOccurrence int) error
}

func (r CurrentAVReference) NativeCloneSelected(cloneRuntime NativeCloneRuntime) (*CurrentImport, error) {
	tree, object, err := r.Resolve()
	if err != nil {
		return nil, err
	}
	origin := r.node.origin
	if origin == nil || origin.tree != tree {
		return nil, errors.New("selected native CURRENT AV lacks its actual import owner")
	}
	return origin.nativeClone(object, tree.clock, cloneRuntime, true)
}
