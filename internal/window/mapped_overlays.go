//go:build libgodot && linux && amd64 && cgo

package window

import (
	"image"
	"slices"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

type spatialOverlay struct {
	spatialFigure
	bounds                 []overlayMeshExtent
	extent                 overlayMeshExtent
	images                 map[image.Point]*overlayImage
	draws                  int
	canonicalHidden, dirty bool
}

type overlayImage struct {
	root  nodeRef
	shift vec3
	area  image.Rectangle
	parts map[int]nodeRef
}

func (o *spatialOverlay) addBounds(b overlayMeshExtent) {
	if len(o.bounds) == 0 {
		o.extent = b
	} else {
		o.extent.area = o.extent.area.Union(b.area)
		o.extent.low = min(o.extent.low, b.low)
		o.extent.high = max(o.extent.high, b.high)
	}
	o.bounds = append(o.bounds, b)
	o.dirty = true
}

func (o *spatialOverlay) release(w *Window, detach bool) {
	if detach {
		for _, im := range o.images {
			w.destroySceneNode(im.root)
		}
	}
	o.spatialFigure.release(w, detach)
	*o = spatialOverlay{}
}

func (o *spatialOverlay) projectImages(l *Land, frame presentation.WorldFrame, grid image.Point, plot float64, images []terrain.CameraImage) error {
	if len(o.bounds) == 0 {
		return nil
	}
	canonical := false
	s := scene{w: l.window}
	for _, query := range images {
		shift := cameraImageShift(frame, query.Frame, plot)
		im := o.images[query.Slot]
		var area image.Rectangle
		if shift == (vec3{}) {
			canonical = true
		} else {
			_, placed := imageAnchors(query.Frame, grid, plot, float64(o.extent.low)*plot, float64(o.extent.high)*plot, groundPanEnabled(frame))
			area = placed.Intersect(o.extent.area)
		}
		if area.Empty() {
			if im != nil {
				o.draws -= len(im.parts)
				l.window.destroySceneNode(im.root)
				delete(o.images, query.Slot)
			}
			continue
		}
		if im == nil {
			im = &overlayImage{root: s.add(l.units.port, "Node3D"), parts: make(map[int]nodeRef)}
			if s.err != nil {
				return s.err
			}
			if o.images == nil {
				o.images = make(map[image.Point]*overlayImage)
			}
			o.images[query.Slot] = im
		}
		if im.shift != shift {
			s.set(im.root, "set_position", shift)
			im.shift = shift
		}
		if im.area == area {
			continue
		}
		for i, b := range o.bounds {
			part := im.parts[i]
			if !b.area.Overlaps(area) {
				if part != nil {
					l.window.destroySceneNode(part)
					delete(im.parts, i)
					o.draws--
				}
				continue
			}
			if part != nil {
				continue
			}
			node := s.add(im.root, "MeshInstance3D")
			if s.err != nil {
				return s.err
			}
			im.parts[i] = node
			o.draws++
			original := o.parts[i].node
			s.copyProperty(original, "get_mesh", node, "set_mesh")
			s.copyProperty(original, "get_material_override", node, "set_material_override")
			s.copyProperty(original, "is_sorting_use_aabb_center", node, "set_sorting_use_aabb_center")
			s.copyProperty(original, "get_sorting_offset", node, "set_sorting_offset")
			s.set(node, "set_layer_mask", mappedOverlayLayer)
			if s.err != nil {
				return s.err
			}
		}
		im.area = area
	}

	for slot, im := range o.images {
		if !slices.ContainsFunc(images, func(query terrain.CameraImage) bool { return query.Slot == slot }) {
			o.draws -= len(im.parts)
			l.window.destroySceneNode(im.root)
			delete(o.images, slot)
		}
	}
	hidden := !canonical
	if o.canonicalHidden != hidden {
		mask := plotGroundLayer
		if canonical {
			mask |= mappedOverlayLayer
		}
		for _, p := range o.parts {
			s.set(p.node, "set_layer_mask", mask)
		}
		o.canonicalHidden = hidden
	}
	o.dirty = false
	return s.err
}
