// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/pc24"
	"errors"
)

type EntitySpatialPlane struct {
	Normal   [3]float32
	Distance float32
}

type EntitySpatialModel interface {
	SpatialVisible() (bool, error)
	SpatialFlags() uint32
	SpatialRootPresent() bool
	SpatialReady() (bool, error)
}

func (o *EntitySpatialOwner) ClearSelection() {
	clear(o.selected)
	o.selected = o.selected[:0]
}

func (o *EntitySpatialOwner) RetireSelectionBuffer() {
	clear(o.selected)
	o.selected = nil
}

func (o *EntitySpatialOwner) SelectAppend(planes [6]EntitySpatialPlane) (fresh []*EntitySpatialEntry, mask uint32, err error) {
	return o.selectOrdinary(planes, nil, nil)
}

type SpatialExclusions struct {
	complete bool
	spheres  []spatialSphere
}

type spatialSphere struct {
	center [3]float32
	radius float32
}

func (x *SpatialExclusions) Covers(view WorldFrame) bool {
	if x == nil || !x.complete {
		return false
	}
	planes, err := view.EntitySpatialPlanes()
	if err != nil {
		return false
	}
	return x.outside(&planes)
}

func (x *SpatialExclusions) outside(planes *[6]EntitySpatialPlane) bool {
	mask := ^uint32(0)
	for _, s := range x.spheres {
		if c, err := entitySpatialClassify(planes, &mask, s.center, s.radius); err != nil || c != 2 {
			return false
		}
	}
	return true
}

type spatialSweep struct {
	planes  [6]EntitySpatialPlane
	include func(EntitySpatialModel) bool
}

func (o *EntitySpatialOwner) SelectPan(planes [6]EntitySpatialPlane, travel, trail [2]float32, include func(EntitySpatialModel) bool) ([]*EntitySpatialEntry, uint32, error) {
	return o.SelectPanObserved(planes, travel, trail, include, nil)
}

func (o *EntitySpatialOwner) SelectPanObserved(planes [6]EntitySpatialPlane, travel, trail [2]float32, include func(EntitySpatialModel) bool, excluded *SpatialExclusions) ([]*EntitySpatialEntry, uint32, error) {
	if excluded != nil {
		*excluded = SpatialExclusions{}
	}
	if travel == ([2]float32{}) && trail == ([2]float32{}) {
		return o.selectOrdinary(planes, nil, excluded)
	}
	if include == nil || !entitySpatialFinite(travel[0]) || !entitySpatialFinite(travel[1]) ||
		!entitySpatialFinite(trail[0]) || !entitySpatialFinite(trail[1]) {
		return nil, 0, errors.New("invalid spatial pan coverage")
	}
	extra := spatialSweep{planes: planes, include: include}
	for i := 2; i < len(planes); i++ {
		p := &extra.planes[i]
		p.Distance += min(0, p.Normal[0]*travel[0]+p.Normal[1]*travel[1], p.Normal[0]*trail[0]+p.Normal[1]*trail[1])
	}
	return o.selectOrdinary(planes, &extra, excluded)
}

func (o *EntitySpatialOwner) selectOrdinary(planes [6]EntitySpatialPlane, extra *spatialSweep, excluded *SpatialExclusions) (fresh []*EntitySpatialEntry, mask uint32, err error) {
	mask = ^uint32(0)
	if o == nil || o.root == nil {
		return nil, mask, errors.New("spatial selection lacks its physical tree")
	}
	first := len(o.selected)
	err = o.root.selectAppend(&planes, &mask, nil, &o.selected, extra, false, excluded)
	if first > len(o.selected) {
		return nil, mask, errors.Join(err, errors.New("spatial callback invalidated the saved selection range"))
	}
	if excluded != nil && err == nil {
		excluded.complete = true
	}
	return o.selected[first:], mask, err
}

func (o *EntitySpatialOwner) SelectFiltered(planes [6]EntitySpatialPlane, accept func(EntitySpatialModel) (bool, error)) ([]*EntitySpatialEntry, error) {
	if o == nil || o.root == nil || accept == nil {
		return nil, errors.New("filtered spatial selection needs a live tree and predicate")
	}
	var selected []*EntitySpatialEntry
	mask := ^uint32(0)
	if err := o.root.selectAppend(&planes, &mask, accept, &selected, nil, false, nil); err != nil {
		return nil, err
	}
	return selected, nil
}

func (n *entitySpatialNode) selectAppend(planes *[6]EntitySpatialPlane, mask *uint32, accept func(EntitySpatialModel) (bool, error), selected *[]*EntitySpatialEntry, extra *spatialSweep, outside bool, excluded *SpatialExclusions) error {
	loose := float32(pc24.Mul(float64(n.owner.config.Coefficient), float64(n.half)))
	radius := loose
	if loose < n.zHalf {
		radius = n.zHalf
	}
	class := uint32(2)
	var err error
	if !outside {
		class, err = entitySpatialClassify(planes, mask, n.center, radius)
		if err != nil {
			return err
		}
	}
	if class == 2 {

		if excluded != nil && !outside && (len(n.entries) != 0 || n.children != [4]*entitySpatialNode{}) {
			excluded.spheres = append(excluded.spheres, spatialSphere{n.center, radius})
		}
		if extra == nil {
			return nil
		}
		outside = true
		class, err = entitySpatialClassify(&extra.planes, mask, n.center, radius)
		if err != nil || class == 2 {
			return err
		}
	}

	for i := 0; i < len(n.entries); i++ {
		e := n.entries[i]
		bounds := planes
		if extra != nil && e != nil && extra.include(e.model) {
			bounds = &extra.planes
		} else if outside {
			continue
		}
		admitted, err := entitySpatialCandidate(e)
		if err != nil {
			return err
		}
		if admitted && accept != nil {
			admitted, err = accept(e.model)
			if err != nil {
				return err
			}
		}
		if !admitted {
			continue
		}
		if class != 0 {
			if e.descriptor == nil {
				return errors.New("reached spatial candidate lacks its live descriptor")
			}
			entryClass, err := entitySpatialClassify(bounds, mask, e.descriptor.Center, e.descriptor.Radius)
			if err != nil {
				return err
			}
			if entryClass == 2 {
				if excluded != nil && !outside {
					excluded.spheres = append(excluded.spheres, spatialSphere{e.descriptor.Center, e.descriptor.Radius})
				}
				continue
			}
		}
		*selected = append(*selected, e)
	}
	for slot := 0; slot < len(n.children); slot++ {
		child := n.children[slot]
		if child != nil {
			if err := child.selectAppend(planes, mask, accept, selected, extra, outside, excluded); err != nil {
				return err
			}
		}
	}
	return nil
}

func entitySpatialCandidate(e *EntitySpatialEntry) (bool, error) {
	if e == nil {
		return false, nil
	}
	m := e.model
	if m == nil {
		return false, errors.New("reached spatial entry lacks its actual model")
	}
	visible, err := m.SpatialVisible()
	if err != nil || !visible {
		return false, err
	}
	flags := m.SpatialFlags()
	if flags&0x20 == 0 || flags&0x40 != 0 || !m.SpatialRootPresent() {
		return false, nil
	}
	ready, err := m.SpatialReady()
	if err != nil {
		return false, err
	}
	return ready, nil
}

func entitySpatialClassify(planes *[6]EntitySpatialPlane, mask *uint32, center [3]float32, radius float32) (uint32, error) {
	for i := uint32(0); i < 6; i++ {
		bit := uint32(1) << i
		if *mask&bit == 0 {
			continue
		}
		p := &planes[i]

		if !entitySpatialFinite(radius) || !entitySpatialFinite(p.Distance) {
			return 0, errors.New("reached spatial plane/radius is outside finite source scope")
		}
		for axis := 0; axis < 3; axis++ {
			if !entitySpatialFinite(center[axis]) || !entitySpatialFinite(p.Normal[axis]) {
				return 0, errors.New("reached spatial plane/center is outside finite source scope")
			}
		}
		d := pc24.Mul(float64(p.Normal[2]), float64(center[2]))
		d = pc24.Add(d, pc24.Mul(float64(p.Normal[0]), float64(center[0])))
		d = pc24.Add(d, pc24.Mul(float64(center[1]), float64(p.Normal[1])))
		d = pc24.Sub(d, float64(p.Distance))
		if d <= -float64(radius) {
			return 2, nil
		}
		*mask = ^bit | *mask
	}
	if *mask != 0 {
		return 1, nil
	}
	return 0, nil
}
