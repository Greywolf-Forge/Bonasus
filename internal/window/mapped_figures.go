//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"image"
	"iter"
)

func hasExtraImage(areas []groundImageArea) bool {
	for _, a := range areas {
		if a.shift != (vec3{}) {
			return true
		}
	}
	return false
}

func (m *mappedTerrain) extraImages(x, y int) iter.Seq[vec3] {
	return func(yield func(vec3) bool) {
		if m == nil {
			return
		}
		keys := regionKeys(image.Rect(x, y, x+2, y+2))
		for _, area := range m.areas {
			if area.shift != (vec3{}) && keys.Overlaps(area.keys) && !yield(area.shift) {
				return
			}
		}
	}
}

type figureImage struct {
	groundCopy
	nodes   []nodeRef
	visible []bool
}

func (f *spatialFigure) releaseImages(w *Window, keep int) {
	for i := keep; i < len(f.images); i++ {
		if w != nil {
			w.destroySceneNode(f.images[i].root)
		}
		f.images[i] = figureImage{}
	}
	f.images = f.images[:keep]
}

func (l *Land) projectFigureImages(f *spatialFigure, x, y int) error {
	if len(f.parts) == 0 {
		return nil
	}
	s := scene{w: l.window}
	used := 0
	for shift := range l.mapped.extraImages(x, y) {
		fresh := used == len(f.images)
		if fresh {
			root := s.add(l.units.port, "Node3D")
			if s.err != nil {
				return s.err
			}
			f.images = append(f.images, figureImage{
				groundCopy: groundCopy{root: root},
				nodes:      make([]nodeRef, len(f.parts)), visible: make([]bool, len(f.parts)),
			})
		}
		im := &f.images[used]
		moved := fresh || im.shift != shift
		if moved {
			s.set(im.root, "set_position", shift)
		}
		for i := range f.parts {
			p := &f.parts[i]
			if p.node == nil {
				continue
			}
			if fresh {
				n := s.add(im.root, "MeshInstance3D")
				im.nodes[i] = n
				s.copyProperty(p.node, "get_mesh", n, "set_mesh")
				s.copyProperty(p.node, "get_material_override", n, "set_material_override")
				s.copyProperty(p.node, "get_transform", n, "set_transform")
				s.copyProperty(p.node, "is_sorting_use_aabb_center", n, "set_sorting_use_aabb_center")
				s.copyProperty(p.node, "get_sorting_offset", n, "set_sorting_offset")
				s.set(n, "set_layer_mask", mappedOverlayLayer)
			}
			if fresh || im.visible[i] != p.visible {
				s.set(im.nodes[i], "set_visible", p.visible)
				im.visible[i] = p.visible
			}
			if moved {
				s.set(im.nodes[i], "force_update_transform")
			}
		}
		if s.err != nil {
			f.releaseImages(l.window, used)
			return s.err
		}
		im.shift = shift
		used++
	}
	f.releaseImages(l.window, used)
	return nil
}

func shiftedMapPoint(origin [3]float32, shift vec3, plot float32) [3]float32 {
	origin[0] += shift.X * plot
	origin[1] -= shift.Z * plot
	return origin
}
