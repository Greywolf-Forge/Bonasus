// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type cityModelRoot struct {
	tree             *nap.CurrentTree
	owner            nap.CurrentAVSlot
	constructorLocal nap.CurrentAVSlot
	argument         nap.CurrentAVSlot
	started          bool
	failure          error
}

func (m *cityModelRoot) fail(err error) error {
	if m.failure == nil {
		m.failure = err
	}
	return m.failure
}

func (m *cityModelRoot) initializeRoot(metadata *entityModelMetadata, call nap.CurrentModelMetadataCall) error {
	if m == nil {
		return errors.New("City model constructor lacks its retained allocation")
	}
	if m.failure != nil {
		return m.failure
	}
	if m.started || !m.owner.Borrow().IsNull() || !m.constructorLocal.Borrow().IsNull() || !m.argument.Borrow().IsNull() {
		return errors.New("City model root constructor already entered")
	}
	m.started = true
	if call.Tree == nil || metadata == nil {
		return m.fail(errors.New("City model constructor lacks its actual namespace or metadata owner"))
	}
	m.tree = call.Tree
	object := m.tree.NewNode("")
	ref, err := m.tree.AVReference(object)
	if err != nil {
		return m.fail(err)
	}
	if err := m.constructorLocal.Set(ref); err != nil {
		return m.fail(err)
	}
	return m.bind(m.constructorLocal.Borrow(), true, metadata, call)
}

func (m *cityModelRoot) bind(ref nap.CurrentAVReference, prepare bool, metadata *entityModelMetadata, call nap.CurrentModelMetadataCall) error {
	if m == nil {
		return errors.New("City model setter lacks its physical owner")
	}
	if m.failure != nil {
		return m.failure
	}
	if !m.started || m.tree == nil || metadata == nil || !m.argument.Borrow().IsNull() {
		return errors.New("City model setter lacks its reached caller or empty parameter slot")
	}
	if !ref.IsNull() {
		tree, _, err := ref.Resolve()
		if err != nil {
			return m.fail(err)
		}
		if tree != m.tree {
			return m.fail(errors.New("City model argument belongs to another CURRENT namespace"))
		}
	}
	if err := m.argument.Set(ref); err != nil {
		return m.fail(err)
	}
	if err := m.owner.Set(m.argument.Borrow()); err != nil {
		return m.fail(err)
	}
	if current := m.owner.Borrow(); !current.IsNull() {
		root, err := m.borrowRoot()
		if err != nil {
			return m.fail(err)
		}
		if prepare {
			if err := m.tree.PrepareUnitProperties(root); err != nil {
				return m.fail(err)
			}
			if err := m.tree.RefreshLightScopes(root); err != nil {
				return m.fail(err)
			}
			if err := m.tree.UpdateAndParents(root, nap.CurrentUpdate{VisitHidden: true, Controllers: true}); err != nil {
				return m.fail(err)
			}
		}

		walkRoot, err := m.borrowRoot()
		if err != nil {
			return m.fail(err)
		}
		call.Tree, call.WalkRoot = m.tree, walkRoot
		var lateRootError error
		call.CurrentRoot = func() int {
			root, err := m.borrowRoot()
			if err != nil && lateRootError == nil {
				lateRootError = err
			}
			return root
		}
		err = metadata.completeModelMetadata(call)
		if lateRootError != nil {
			return m.fail(lateRootError)
		}
		if err != nil {
			return m.fail(err)
		}
	}
	if err := m.argument.Clear(); err != nil {
		return m.fail(err)
	}
	return nil
}

func (m *cityModelRoot) releaseConstructorLocal() error {
	if m == nil {
		return nil
	}
	return m.constructorLocal.Clear()
}

func (m *cityModelRoot) releaseModelOwner() error {
	if m == nil {
		return nil
	}
	if err := m.owner.Clear(); err != nil {
		return err
	}
	return nil
}

func (m *cityModelRoot) borrowRoot() (int, error) {
	ref := m.owner.Borrow()
	if ref.IsNull() {
		return -1, nil
	}
	tree, root, err := ref.Resolve()
	if err != nil {
		return -1, err
	}
	if tree != m.tree {
		return -1, errors.New("City model owner moved outside its CURRENT namespace")
	}
	return root, nil
}

func (m *cityModelRoot) setImmediateScale(fields *presentation.UnitEntityFields, value float32) error {
	return setEntityImmediateScale(fields, value,
		func() (float64, error) { return 1, nil },
		func() (*nap.CurrentTree, int, error) {
			root, err := m.borrowRoot()
			return m.tree, root, err
		}, nil)
}
