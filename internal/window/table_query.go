//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"fmt"
	"image"
	"math"
)

type tableControlQuery func(gfc.TableCell) (image.Point, error)

func (s *scene) screenTableControlQuery(scr gfc.Screen, table gfc.ScreenWidget) tableControlQuery {
	controls := make(map[uint64]gfc.ScreenWidget)
	for _, child := range scr.Widgets {
		if child.Parent == table.Name {
			controls[child.Allocation()] = child
		}
	}
	return func(cell gfc.TableCell) (image.Point, error) {
		child, ok := controls[cell.Control]
		if !ok || cell.Control == 0 || child.Name != cell.ControlName || cell.Kind != gfc.TableControl {
			return image.Point{}, fmt.Errorf("table %s has a stale embedded control %s/%d", table.Name, cell.ControlName, cell.Control)
		}
		a, err := s.attachedLeaf(scr, child)
		if err != nil {
			return image.Point{}, err
		}
		preferred, err := a.preferred()
		if err != nil {
			return image.Point{}, err
		}
		return image.Pt(preferred[0], preferred[1]), nil
	}
}

func tableChildHeight(t *gfc.Table, query tableControlQuery) func(gfc.TablePosition) (int32, error) {
	return func(pos gfc.TablePosition) (int32, error) {
		cell, ok := t.Cells[pos]
		if !ok {
			return 0, nil
		}
		if cell.Kind != gfc.TableControl || query == nil {
			return 0, fmt.Errorf("table first-row item %v needs an actual preferred query", pos)
		}
		size, err := query(cell)
		if err != nil {
			return 0, err
		}
		if size.Y < 0 || size.Y > math.MaxInt32 {
			return 0, fmt.Errorf("invalid table child height %d", size.Y)
		}
		return int32(size.Y), nil
	}
}
