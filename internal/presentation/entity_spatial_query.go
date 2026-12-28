// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/pc24"
)

func (o *EntitySpatialOwner) QueryAppend(center [2]float32, radius float32, predicate func(*EntitySpatialEntry) (bool, error), output *[]*EntitySpatialEntry) error {
	if o == nil || o.root == nil {
		return errors.New("spatial circle query lacks its physical tree")
	}
	return o.root.queryAppend(center, radius, predicate, output)
}

func (n *entitySpatialNode) queryAppend(center [2]float32, radius float32, predicate func(*EntitySpatialEntry) (bool, error), output *[]*EntitySpatialEntry) error {
	class, err := n.queryClass(center, radius)
	if err != nil || class == 2 {
		return err
	}
	for index := 0; index < len(n.entries); index++ {
		entry := n.entries[index]
		if entry == nil || predicate == nil {
			return errors.New("reached spatial circle query lacks its entry/predicate")
		}
		admitted, err := predicate(entry)
		if err != nil {
			return err
		}
		if !admitted {
			continue
		}

		if class != 0 {
			admitted, err = entitySpatialCircleCandidate(entry.descriptor, center, radius)
			if err != nil {
				return err
			}
			if !admitted {
				continue
			}
		}
		if output == nil {
			return errors.New("spatial circle query reached an absent output vector")
		}
		*output = append(*output, entry)
	}
	for slot := 0; slot < len(n.children); slot++ {
		if child := n.children[slot]; child != nil {
			if err := child.queryAppend(center, radius, predicate, output); err != nil {
				return err
			}
		}
	}
	return nil
}

func (n *entitySpatialNode) queryClass(center [2]float32, radius float32) (uint32, error) {
	if !entitySpatialFinite(n.owner.config.Coefficient) || !entitySpatialFinite(n.half) {
		return 0, errors.New("spatial circle query node scale is outside finite source scope")
	}
	half := float32(pc24.Mul(float64(n.owner.config.Coefficient), float64(n.half)))
	if !entitySpatialFinite(half) {
		return 0, errors.New("spatial circle query loose half store overflow")
	}
	var qLow, qHigh, nodeLow, nodeHigh [2]float32
	for axis := 0; axis < 2; axis++ {
		if !entitySpatialFinite(center[axis]) || !entitySpatialFinite(radius) {
			return 0, errors.New("spatial circle query operand is outside finite source scope")
		}
		qLow[axis] = float32(pc24.Sub(float64(center[axis]), float64(radius)))
		if !entitySpatialFinite(n.center[axis]) {
			return 0, errors.New("spatial circle query node center is outside finite source scope")
		}
		nodeHigh[axis] = float32(pc24.Add(float64(half), float64(n.center[axis])))
		if !entitySpatialFinite(qLow[axis]) || !entitySpatialFinite(nodeHigh[axis]) {
			return 0, errors.New("spatial circle query upper comparison store overflow")
		}
		if qLow[axis] > nodeHigh[axis] {
			return 2, nil
		}
		qHigh[axis] = float32(pc24.Add(float64(radius), float64(center[axis])))
		nodeLow[axis] = float32(pc24.Sub(float64(n.center[axis]), float64(half)))
		if !entitySpatialFinite(qHigh[axis]) || !entitySpatialFinite(nodeLow[axis]) {
			return 0, errors.New("spatial circle query lower comparison store overflow")
		}
		if qHigh[axis] < nodeLow[axis] {
			return 2, nil
		}
	}
	if qLow[0] >= nodeLow[0] && qHigh[0] <= nodeHigh[0] &&
		qLow[1] >= nodeLow[1] && qHigh[1] <= nodeHigh[1] {
		return 0, nil
	}
	return 1, nil
}

func entitySpatialCircleCandidate(descriptor *UnitSpatialDescriptor, center [2]float32, radius float32) (bool, error) {
	if descriptor == nil {
		return false, errors.New("spatial circle candidate lost its live descriptor")
	}
	if !entitySpatialFinite(descriptor.Center[0]) || !entitySpatialFinite(center[0]) {
		return false, errors.New("spatial circle candidate X is outside finite source scope")
	}
	dx := float32(pc24.Sub(float64(descriptor.Center[0]), float64(center[0])))
	if !entitySpatialFinite(dx) {
		return false, errors.New("spatial circle candidate X store overflow")
	}
	if !entitySpatialFinite(descriptor.Center[1]) || !entitySpatialFinite(center[1]) {
		return false, errors.New("spatial circle candidate Y is outside finite source scope")
	}
	dy := float32(pc24.Sub(float64(descriptor.Center[1]), float64(center[1])))
	if !entitySpatialFinite(dy) {
		return false, errors.New("spatial circle candidate Y store overflow")
	}
	if !entitySpatialFinite(radius) || !entitySpatialFinite(descriptor.Radius) {
		return false, errors.New("spatial circle candidate radius is outside finite source scope")
	}
	sum := pc24.Add(float64(radius), float64(descriptor.Radius))
	distance := pc24.Add(pc24.Mul(float64(dy), float64(dy)), pc24.Mul(float64(dx), float64(dx)))
	return !(pc24.Mul(sum, sum) < distance), nil
}
