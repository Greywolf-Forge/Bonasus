// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/minimap"
)

type MinimapCameraBorrow struct {
	owner   *Owner
	handle  uint64
	surface *minimap.Surface
}

func (o *Owner) BorrowMainMinimapForCamera() (MinimapCameraBorrow, bool) {
	if o == nil {
		return MinimapCameraBorrow{}, false
	}
	s := o.mainScreen()
	if s == nil || s.Minimap.surface == nil {
		return MinimapCameraBorrow{}, false
	}
	return MinimapCameraBorrow{owner: o, handle: s.handle, surface: s.Minimap.surface}, true
}

func (b MinimapCameraBorrow) current() (*Minimap, error) {
	if b.owner == nil || b.surface == nil {
		return nil, errors.New("camera minimap read has no actual borrowed child")
	}
	s, _ := b.owner.findScreen(b.handle)
	if s == nil || s.Minimap.surface != b.surface {
		return nil, errors.New("camera minimap child was replaced before its reached read")
	}
	return &s.Minimap, nil
}

func (b MinimapCameraBorrow) ExternalSourceKnownNull() (bool, error) {
	m, err := b.current()
	if err != nil {
		return false, err
	}
	return !m.External, nil
}

func (b MinimapCameraBorrow) Requested() (minimap.Edges, error) {
	m, err := b.current()
	if err != nil {
		return minimap.Edges{}, err
	}
	return m.Section.Requested, nil
}

func (b MinimapCameraBorrow) MarkCameraChanged() error {
	m, err := b.current()
	if err != nil {
		return err
	}
	if m.camera == nil {
		return errors.New("camera minimap child has no physical constructor state")
	}
	m.camera.changed = true
	return nil
}
