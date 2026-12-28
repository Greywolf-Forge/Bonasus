//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"bonasusx5/internal/gfc"
	"errors"
)

type activityContextProperty struct {
	receiver *nativeControlReceiver
}

var _ gfc.ControlContextProperty = (*activityContextProperty)(nil)

func (p *activityContextProperty) control() (*activityControl, error) {
	if p == nil || p.receiver == nil {
		return nil, gfc.ErrControlContextAdapter
	}
	r := p.receiver
	n, ok := r.owner.(*activityControl)
	if !ok || n == nil || n.receiver != r || p != &r.activityProperty || r.runtime == nil {
		return nil, gfc.ErrControlContextAdapter
	}

	if _, held := r.runtime.receivers[r]; !held || (r.retired && r.holds == 0) {
		return nil, gfc.ErrControlContextAdapter
	}
	return n, nil
}

func (p *activityContextProperty) SameContextProperty(other gfc.ControlContextProperty) bool {
	q, ok := other.(*activityContextProperty)
	return ok && p != nil && p == q
}

func (p *activityContextProperty) ContextControlFromProperty() (activityRef, error) {
	n, err := p.control()
	if err != nil {
		return activityRef{}, err
	}
	return n.ref, nil
}

func (p *activityContextProperty) IsContextControl() (bool, error) {
	n, err := p.control()
	if err != nil {
		return false, err
	}

	_, err = n.contextClassName()
	return err == nil, err
}

func (n *activityControl) contextClassName() (string, error) {
	switch {
	case n.class == gfc.ActivityUnresolved && n.ref == (activityRef{}):
		return "CvGSurfaceCtrl", nil
	case n.class == gfc.ActivityScreenRoot && n.ref.Screen != 0 && n.ref.Allocation == 0:
		return "CvGInterfaceScreenWindow", nil
	case n.class == gfc.ActivityTable && n.ref.Screen != 0 && n.ref.Allocation != 0:
		return "CvTableCtrl", nil
	case n.class == gfc.ActivityTextList && n.ref.Screen != 0 && n.ref.Allocation != 0:
		return "SimpleListCtrl", nil
	default:
		return "", gfc.ErrControlContextAdapter
	}
}

func (p *activityContextProperty) QueryContextControl(query gfc.PropertyTypeRef) (focusTarget, error) {
	n, err := p.control()
	if err != nil {
		return focusTarget{}, err
	}
	name, err := n.contextClassName()
	if err != nil {
		return focusTarget{}, err
	}

	class, ok := p.receiver.runtime.properties.LookupClass(name)
	if !ok {
		return focusTarget{}, gfc.ErrControlContextAdapter
	}
	offset, present, err := class.QueryClassOffset(query)
	if err != nil {
		return focusTarget{}, errors.Join(gfc.ErrControlContextAdapter, err)
	}
	if !present {
		return focusTarget{}, nil
	}
	if offset != 0 {
		return focusTarget{}, gfc.ErrControlContextAdapter
	}
	return focusTarget{Ref: n.ref, Present: true}, nil
}

func (a *windowActivity) ContextQueryClass(slot gfc.ControlContextQuerySlot) (gfc.PropertyTypeRef, error) {
	if a == nil || a.window == nil || a.window.nativeMessages == nil {
		return gfc.PropertyTypeRef{}, gfc.ErrControlContextAdapter
	}
	m := a.window.nativeMessages
	if !m.ready || m.closing || m.closed {
		return gfc.PropertyTypeRef{}, gfc.ErrControlContextAdapter
	}
	var name string
	switch slot {
	case gfc.ControlContextMode2Query:
		name = "GCtrl"
	case gfc.ControlContextBoundsQuery:
		name = "GObject"
	default:
		return gfc.PropertyTypeRef{}, gfc.ErrControlContextAdapter
	}
	class, ok := m.properties.LookupClass(name)
	if !ok {
		return gfc.PropertyTypeRef{}, gfc.ErrControlContextAdapter
	}
	return class, nil
}

func (a *windowActivity) OwnContextProperty(ref activityRef) (gfc.ControlContextProperty, error) {
	n, err := a.lookup(ref)
	if err != nil {
		return nil, err
	}
	return &n.receiver.activityProperty, nil
}

func (a *windowActivity) ContextParentProperty(ref activityRef) (gfc.ControlContextProperty, error) {
	n, err := a.lookup(ref)
	if err != nil {
		return nil, err
	}
	if n.contextParent == nil {
		return nil, nil
	}
	return n.contextParent, nil
}
