// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/lsystem"
)

type currentDrawScope uint8

const (
	drawAll currentDrawScope = iota
	drawRuntime
	drawPlot
)

type CurrentDrawObject struct {
	cull     CurrentCullProjection
	View     CurrentView
	Object   int
	Source   string
	Particle bool

	LegacyParticle bool
}

func (s *CurrentTree) VisitCurrentDrawObjects(root int, visit func(CurrentDrawObject) error) error {
	if s != nil && s.drawPublication != nil {
		return s.drawPublication.visit(s, root, visit)
	}
	return s.visitCurrentDrawObjects(root, drawAll, nil, visit)
}

func (s *CurrentTree) VisitCurrentRuntimeDrawObjects(root int, visit func(CurrentDrawObject) error) error {
	return s.visitCurrentDrawObjects(root, drawRuntime, nil, visit)
}

func (s *CurrentTree) VisitCurrentPlotDrawObjects(root int, ordinaryViews []CurrentView, visit func(CurrentDrawObject) error) error {
	return s.visitCurrentDrawObjects(root, drawPlot, ordinaryViews, visit)
}

func (s *CurrentTree) visitCurrentDrawObjects(root int, scope currentDrawScope, ordinaryViews []CurrentView, visit func(CurrentDrawObject) error) error {
	var err error
	root, err = s.currentDrawRoot(root)
	if err != nil || visit == nil {
		return errors.New("CURRENT draw walk lacks its root/receiver")
	}

	scopes := make([]CurrentView, len(ordinaryViews))
	for index, view := range ordinaryViews {
		if view.Import < 0 || view.Import >= len(s.imports) ||
			view.Space >= 0 && !s.valid(view.Space) {
			return errors.New("CURRENT Plot draw has an invalid borrowed model view")
		}
		view.Root, err = s.currentDrawRoot(view.Root)
		if err != nil {
			return err
		}
		scopes[index] = view
	}
	var walk func(int) error
	walk = func(id int) error {
		if !s.VisibleFrom(root, id) {
			return nil
		}
		n := s.nodes[id]

		if scope == drawPlot && n.local.Scale == 0 && n.world.Scale == 0 {
			if err := lsystem.ValidateInstanceTransform(n.local); err != nil {
				return err
			}
			return lsystem.ValidateInstanceTransform(n.world)
		}
		origin := n.currentDrawImport()
		selected := scope == drawAll || origin != nil && origin.runtime != nil
		if !selected && origin != nil {
			for _, view := range scopes {
				if origin == s.imports[view.Import] && s.VisibleFrom(view.Root, id) {
					selected = true
					break
				}
			}
		}
		if selected && (n.particle() || n.legacyParticle() || n.shape != nil) {
			if origin == nil {
				if _, _, err := s.generatedTriangleGeometry(id); err != nil {
					return err
				}
				item := CurrentDrawObject{View: CurrentView{Import: -1, Root: root, Space: -1}, Object: id}
				if err := visit(item); err != nil {
					return err
				}
			} else if origin.rig == nil {
				return unsupportedCurrent("CURRENT draw object%d lost its physical source", id)
			} else {
				view, err := origin.View(root, -1)
				if err != nil {
					return err
				}
				if err := visit(CurrentDrawObject{View: view, Object: id, Source: origin.rig.sourcePath, Particle: n.particle(), LegacyParticle: n.legacyParticle()}); err != nil {
					return err
				}
			}
		}
		for _, child := range n.children {
			if child >= 0 {
				if err := walk(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(root)
}

func (n *plotCurrentAV) currentDrawImport() *CurrentImport {
	if n.origin != nil {
		return n.origin
	}
	return n.drawOrigin
}

func (s *CurrentTree) currentDrawRoot(root int) (int, error) {
	if s == nil {
		return -1, errors.New("invalid CURRENT draw root")
	}
	for step := 0; step <= len(s.nodes); step++ {
		if root < 0 || root >= len(s.nodes) || s.nodes[root] == nil {
			break
		}
		if next := s.nodes[root].replacement; next != 0 {
			root = next - 1
			continue
		}
		if s.valid(root) {
			return root, nil
		}
		break
	}
	return -1, errors.New("invalid CURRENT draw replacement root")
}
