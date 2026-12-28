// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *CurrentTree) generatedDrawTransform(root, object int, eye NIFVec3, basis NIFMatrix3Raw, projections ...CurrentCullProjection) (transform [12]float64, err error) {
	if len(projections) > 1 {
		return transform, unsupportedCurrent("generated draw accepts only one cull span")
	}
	if len(projections) != 0 && !projections[0].IsZero() {
		projection := projections[0]
		item, err := projection.Row(0)
		if err != nil || projection.Len() != 1 || item.Object != object || item.View.Root != root {
			return transform, unsupportedCurrent("generated draw lost its exact cull output ordinal")
		}
		if err := projection.validateItem(s, item); err != nil {
			return transform, err
		}
		if err := projection.checkEyeBasis(&eye, &basis); err != nil {
			return transform, err
		}
		raw := rawPlotTransform(s.nodes[object].world)
		world := matrix(&raw)
		copy(transform[:9], world.basis[:])
		copy(transform[9:], world.t[:])
		return transform, nil
	}
	if !s.VisibleFrom(root, object) {
		return transform, errors.New("generated color draw was not reached through its visible root")
	}

	var chain []int
	for id := object; ; id = s.nodes[id].parent {
		if !s.valid(id) || len(chain) > len(s.nodes) {
			return transform, errors.New("generated draw has a broken parent chain")
		}
		chain = append(chain, id)
		if id == root {
			break
		}
	}
	pose := Pose{Viewpoint: &eye, CameraBasis: &basis}
	correction, corrected := matrixRawIdentity(), false
	world := matrixRawIdentity()
	for index := len(chain) - 1; index >= 0; index-- {
		node := s.nodes[chain[index]]
		raw := rawPlotTransform(node.world)
		base := matrix(&raw)
		world = base
		if corrected {
			world = correction.compose(base)
		}
		if mode := node.projectedBillboardMode(); mode != nil {
			billboard := NIFRecordRange{Name: node.record.Name, BillboardMode: mode}
			world, err = pose.faceBillboard(&billboard, world)
			if err != nil {
				return transform, err
			}
			back, invErr := base.inverse()
			if invErr != nil {
				return transform, invErr
			}
			correction, corrected = world.compose(back), true
		}
	}
	copy(transform[:9], world.basis[:])
	copy(transform[9:], world.t[:])
	return transform, nil
}
