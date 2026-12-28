//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"cmp"
	"errors"
	"slices"
)

type UnitNativeVisibility struct {
	Serial, Generation, Frame, AppliedFrame uint64
	Incarnation                             uint32
	Parent                                  bool
	Member                                  int
	CompletedDraw                           uint64
	NativeObserved                          bool
	Parts, NativeNodes, InstancedParts      int
	CachedVisibleParts                      int
	NativeLocalVisibleParts                 int
	NativeVisibleInTreeParts                int
}

func (l *Land) ObserveCurrentUnits() ([]UnitNativeVisibility, error) {
	if l == nil || l.units == nil {
		return nil, errors.New("Unit native observation lacks its active Land")
	}
	progress, err := l.window.DrawProgress()
	if err != nil {
		return nil, err
	}
	if progress.Completed == 0 || progress.Begun != progress.Completed {
		return nil, errors.New("Unit native observation requires a completed Step")
	}
	s := scene{w: l.window}
	var rows []UnitNativeVisibility
	for key, figure := range l.units.figures {
		if key.flag || key.ordinaryEffect() || figure.current == nil {
			continue
		}
		current := figure.current
		row := UnitNativeVisibility{
			Serial: key.serial, Generation: current.generation,
			Incarnation: current.incarnation, Frame: current.frame,
			AppliedFrame: l.unitFrameOrdinal, Parent: key.parent,
			Member: key.member, CompletedDraw: progress.Completed,
			Parts: len(figure.parts),
		}
		for _, part := range figure.parts {
			if part.visible {
				row.CachedVisibleParts++
			}
			if part.node == nil {
				continue
			}
			row.NativeNodes++
			node := part.node
			if part.skinGroup != nil {

				node = part.skinGroup.node
				if node == nil {
					return nil, errors.New("retired Unit instance in native visibility observation")
				}
				row.InstancedParts++
			}
			if s.integer(node, "is_visible") != 0 {
				row.NativeLocalVisibleParts++
			}
			if s.integer(node, "is_visible_in_tree") != 0 {
				row.NativeVisibleInTreeParts++
			}
			if s.err != nil {
				return nil, s.err
			}
		}
		row.NativeObserved = true
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b UnitNativeVisibility) int {
		if order := cmp.Compare(a.Serial, b.Serial); order != 0 {
			return order
		}
		if a.Parent != b.Parent {
			if a.Parent {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.Member, b.Member)
	})
	return rows, nil
}
