// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
)

func (w *WorldFlagCurrentOwner) RootPresent() bool { return w != nil && !w.outer.Borrow().IsNull() }
func (w *WorldFlagCurrentOwner) Retired() bool     { return w == nil || w.retired }
func (w *WorldFlagCurrentOwner) Error() error {
	if w == nil {
		return errors.New("WorldFlag has no physical owner")
	}
	return w.require()
}
func (w *WorldFlagCurrentOwner) Position(point [3]float32) (bool, error) {
	if err := w.require(); err != nil {
		return false, err
	}
	root, err := w.Root()
	if err != nil {
		return false, err
	}
	local, err := w.tree.Local(root)
	if err != nil {
		return false, err
	}
	if local.Translation == point {
		return false, nil
	}
	local.Translation = point
	w.phase = "flag appearance: set local position"
	if err := w.tree.SetLocal(root, local); err != nil {
		return false, w.failed(err)
	}
	w.fields.Flags |= 2
	return true, nil
}
func (w *WorldFlagCurrentOwner) Selected(selected bool) {
	w.fields.Flags &^= 0x80
	if selected {
		w.fields.Flags |= 0x80
	}
}
func (w *WorldFlagCurrentOwner) RootHidden() (bool, error) {
	root, err := w.Root()
	if err != nil {
		return false, err
	}
	return w.tree.Hidden(root)
}
func (w *WorldFlagCurrentOwner) SetRootHidden(hidden bool) error {
	if err := w.require(); err != nil {
		return err
	}
	root, err := w.Root()
	if err != nil {
		return err
	}
	if err = w.tree.Hide(root, hidden); err != nil {
		return w.failed(err)
	}
	w.fields.Flags |= 2
	return nil
}
func (w *WorldFlagCurrentOwner) GlowHidden() (bool, error) {
	_, glow, err := w.glow.Borrow().Resolve()
	if err != nil {
		return false, err
	}
	return w.tree.Hidden(glow)
}
func (w *WorldFlagCurrentOwner) SetGlowHidden(hidden bool) error {
	if err := w.require(); err != nil {
		return err
	}
	_, glow, err := w.glow.Borrow().Resolve()
	if err != nil {
		return err
	}
	if err = w.tree.Hide(glow, hidden); err != nil {
		return w.failed(err)
	}
	return nil
}

func (w *WorldFlagCurrentOwner) ApplyGlowAlpha(alpha float32) (err error) {
	if err = w.require(); err != nil {
		return err
	}
	w.phase = fmt.Sprintf("flag appearance: glow opacity (%g) %s", alpha, w.glowFile)
	defer func() { err = w.failed(err) }()
	if w.glow.Borrow().IsNull() {
		return nil
	}
	_, glow, err := w.glow.Borrow().Resolve()
	if err != nil {
		return err
	}
	var visit func(int) error
	visit = func(object int) error {
		if object < 0 {
			return nil
		}
		first, found, err := w.tree.LocalPropertyReference(object, "NiMaterialProperty")
		if err != nil {
			return err
		}
		if found {
			if _, err = first.Material(); err != nil {
				return err
			}
			second, present, err := w.tree.LocalPropertyReference(object, "NiMaterialProperty")
			if err != nil {
				return err
			}
			if !present {
				return errors.New("flag appearance: lost the first material during the second lookup")
			}
			if _, err = second.Material(); err != nil {
				return err
			}
			if err = second.SetMaterialAlpha(alpha); err != nil {
				return err
			}
		}
		if !w.tree.IsNode(object) {
			return nil
		}
		for slot := 0; ; slot++ {
			count, err := w.tree.ChildSlotCount(object)
			if err != nil {
				return err
			}
			if slot >= count {
				return nil
			}
			child, err := w.tree.Child(object, slot)
			if err != nil {
				return err
			}
			if err = visit(child); err != nil {
				return err
			}
		}
	}
	return visit(glow)
}

func (w *WorldFlagCurrentOwner) GlowRoot() (int, error) {
	if err := w.require(); err != nil {
		return -1, err
	}
	ref := w.glow.Borrow()
	if ref.IsNull() {
		return -1, nil
	}
	_, root, err := ref.Resolve()
	return root, err
}
