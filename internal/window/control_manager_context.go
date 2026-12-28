//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/gfc"
)

type managerContextProperty struct {
	manager *nativeControlMessageRuntime
}

var _ gfc.ControlContextProperty = (*managerContextProperty)(nil)

func (p *managerContextProperty) owner() (*nativeControlMessageRuntime, error) {
	if p == nil || p.manager == nil {
		return nil, gfc.ErrControlContextAdapter
	}
	m := p.manager
	if p != &m.contextProperty || !m.ready || m.window == nil ||
		m.window.nativeMessages != m || m.window.native == nil {
		return nil, gfc.ErrControlContextAdapter
	}
	if err := m.window.check(); err != nil {
		return nil, errors.Join(gfc.ErrControlContextAdapter, err)
	}

	return m, nil
}

func (m *nativeControlMessageRuntime) borrowContextProperty() (gfc.ControlContextProperty, error) {
	if m == nil || !m.ready || m.closing || m.closed {
		return nil, gfc.ErrControlContextAdapter
	}
	p := &m.contextProperty
	if _, err := p.owner(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *managerContextProperty) SameContextProperty(other gfc.ControlContextProperty) bool {
	q, ok := other.(*managerContextProperty)
	return ok && p != nil && p == q
}

func (p *managerContextProperty) IsContextControl() (bool, error) {
	_, err := p.owner()
	return false, err
}

func (p *managerContextProperty) ContextControlFromProperty() (activityRef, error) {

	return activityRef{}, gfc.ErrControlContextAdapter
}

func (p *managerContextProperty) QueryContextControl(query gfc.PropertyTypeRef) (focusTarget, error) {
	m, err := p.owner()
	if err != nil {
		return focusTarget{}, err
	}

	class, ok := m.properties.LookupClass("GCtrlManager")
	if !ok {
		return focusTarget{}, gfc.ErrControlContextAdapter
	}
	_, present, err := class.QueryClassOffset(query)
	if err != nil {
		return focusTarget{}, errors.Join(gfc.ErrControlContextAdapter, err)
	}
	if !present {
		return focusTarget{}, nil
	}

	return focusTarget{}, gfc.ErrControlContextAdapter
}
