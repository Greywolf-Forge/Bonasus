// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (m *ordinaryEffectModel) releaseModelRoot() error {
	if m.animation != nil {
		return m.rootOwner.Clear()
	}
	return m.asset.ReleaseRoot()
}

type ordinaryEffectRetirement struct {
	unregister  func(*ordinaryEffectModel) error
	releaseRoot func(*ordinaryEffectModel) error
	afterRoot   func(*ordinaryEffectModel) error
}

func (m *ordinaryEffectModel) retire(c ordinaryEffectRetirement) error {
	if m == nil || m.retired {
		return errors.New("ordinary model destructor lacks its live physical owner")
	}
	if m.root >= 0 {
		parent, err := m.tree.Parent(m.root)
		if err != nil {
			return err
		}
		if parent >= 0 {
			if err := m.tree.Detach(m.root); err != nil {
				return err
			}
		}
	}
	if err := m.animation.retire(); err != nil {
		return err
	}
	if err := m.attachment.Clear(); err != nil {
		return err
	}
	unregister := func() error {
		if m.fields.Descriptor == nil {
			return nil
		}
		if c.unregister == nil {
			return &nap.UnsupportedCurrent{Operation: "effect: spatial unregister handler is missing"}
		}
		return c.unregister(m)
	}
	if err := unregister(); err != nil {
		return err
	}

	if err := m.alphaState.RetireBuffers(); err != nil {
		return err
	}

	if m.root >= 0 {
		if c.releaseRoot == nil {
			return &nap.UnsupportedCurrent{Operation: "effect: scene root has no release handler"}
		}
		if err := c.releaseRoot(m); err != nil {
			return err
		}
		m.root, m.origin, m.asset = -1, nil, nil
	}
	if c.afterRoot == nil {
		return &nap.UnsupportedCurrent{Operation: "effect: application shutdown has no UI cleanup handler"}
	}
	if err := c.afterRoot(m); err != nil {
		return err
	}
	if err := unregister(); err != nil {
		return err
	}
	m.metadata.RetireBuffers()
	m.tree = nil
	return nil
}
