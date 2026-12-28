// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

type UnitCurrentParentRole uint8

const (
	UnitCurrentParentModel UnitCurrentParentRole = iota
	UnitCurrentParentOverlay8C
	UnitCurrentParentOverlay90
)

type UnitCurrentParentDraw struct {
	Role        UnitCurrentParentRole
	RenderClass int32
	Tree        *nap.CurrentTree
	Root        int
	Geometry    []int
	Views       []UnitCurrentView
	Packet      *UnitParentRenderPacket `json:"-"`
}

func (d *UnitCurrentParentDraw) ValidateProjection() error {
	if d == nil || d.Root < 0 || d.Role > UnitCurrentParentOverlay90 {
		return errors.New("Parent draw lacks its physical role/root")
	}
	if d.Packet == nil {
		if d.Tree == nil {
			return errors.New("Parent draw lacks its immutable projection")
		}
		return nil
	}
	if d.Role != UnitCurrentParentModel || d.Tree != nil ||
		len(d.Geometry) != 0 || len(d.Views) != 0 ||
		d.Packet.Root() != d.Root || d.Packet.Geometry() < 0 || d.Packet.Geometry() == d.Root {
		return errors.New("Parent packet changed its exclusive generated-health occurrence")
	}
	return nil
}
