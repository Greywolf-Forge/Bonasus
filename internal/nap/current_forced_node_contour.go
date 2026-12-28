// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/pc24"
)

func (r CurrentAVReference) ForceContourNodes(name string, source func() (PlotContourSite, error)) error {
	if err := r.UpdateSelected(0, false); err != nil {
		return err
	}
	if source == nil {
		return errors.New("forced node contour has no reached plot site")
	}
	site, err := source()
	if err != nil {
		return err
	}
	if site.Height == nil {
		return errors.New("forced node contour has no current terrain sampler")
	}
	base, err := site.Height([3]float32{site.Point[0], site.Point[1], 0})
	if err != nil {
		return err
	}
	query := avASCIIName(name)
	var visit func(CurrentAVReference) error
	visit = func(ref CurrentAVReference) error {
		if ref.IsNull() {
			return nil
		}
		if err := ref.live(); err != nil {
			return err
		}
		n := ref.node
		if !n.namePresent {
			return unsupportedCurrent("forced node contour reached a NULL physical AV name")
		}

		if avASCIIName(n.record.Name) == query {
			at := [3]float32{
				float32(pc24.Add(float64(site.Point[0]), float64(n.world.Translation[0]))),
				float32(pc24.Add(float64(site.Point[1]), float64(n.world.Translation[1]))),
				float32(pc24.Add(float64(base), float64(n.world.Translation[2]))),
			}
			height, err := site.Height(at)
			if err != nil {
				return err
			}
			if err := ref.live(); err != nil {
				return err
			}

			n.local.Translation[2] = float32(pc24.Add(pc24.Sub(float64(height), float64(base)), float64(n.local.Translation[2])))
			tree, object, err := ref.Resolve()
			if err != nil {
				return err
			}
			if err := tree.Update(object, CurrentUpdate{VisitHidden: true}); err != nil {
				return err
			}
		}
		tree, object, err := ref.Resolve()
		if err != nil {
			return err
		}
		if !tree.IsNode(object) {
			return nil
		}
		size, err := currentAVChildSlotCount(n)
		if err != nil {
			return err
		}
		for slot := 0; slot < size; slot++ {

			tree, _, err := ref.Resolve()
			if err != nil {
				return err
			}
			if child := n.children[slot]; child >= 0 {
				if !tree.valid(child) {
					return errors.New("forced node contour reached an invalid child slot")
				}
				if err := visit(CurrentAVReference{node: tree.nodes[child]}); err != nil {
					return err
				}
			}

			size, err = currentAVChildSlotCount(n)
			if err != nil {
				return err
			}
		}
		return nil
	}
	return visit(r)
}
