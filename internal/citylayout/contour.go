// SPDX-License-Identifier: MIT
package citylayout

import (
	"fmt"
	"slices"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/terrain"
)

func (s *Scene) contourShadows(h *terrain.Relief, body lsystem.DefinitionTransform, offset float32) error {
	const p = lsystem.DefinitionPrecision24
	for i := range s.Parts {
		part := &s.Parts[i]
		if !part.Source.Shadow {
			continue
		}
		shadow := *part.Source
		shadow.Shapes = slices.Clone(shadow.Shapes)
		for j := range shadow.Shapes {
			g := &shadow.Shapes[j]
			local, err := lsystem.ComposeInstanceTransform(part.Local, g.Local, p)
			if err != nil {
				return err
			}
			if part.Building < 0 {
				g.Shape, err = h.ContourCityBatch(*g.Shape, body, local)
				if err != nil {
					return fmt.Errorf("city shadow batch %q shape %d: %w", part.Path, j, err)
				}
				continue
			}

			world, err := lsystem.ComposeSceneWorldTransform(body, local, p)
			if err != nil {
				return err
			}
			contour, err := h.ContourModel(*g.Shape, world, body.Translation[2], offset, false)
			if err != nil {
				return fmt.Errorf("city shadow %q shape %d: %w", part.Path, j, err)
			}
			g.Shape = &contour.Shape
		}
		part.Source = &shadow
	}
	return nil
}
