//go:build libgodot && linux && amd64 && cgo

package window

import (
	"image"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

type groundImageArea struct {
	keys  image.Rectangle
	shift vec3
}
type groundCopy struct {
	root  nodeRef
	shift vec3
}

type groundRegion struct {
	*plotPatch
	shift  vec3
	copies []groundCopy
}

func cameraImageShift(frame, query presentation.WorldFrame, plot float64) vec3 {
	var shift vec3
	if query.Eye[0] != frame.Eye[0] {
		shift.X = float32((float64(float32(frame.Eye[0])) - query.Eye[0]) / plot)
	}
	if query.Eye[1] != frame.Eye[1] {
		shift.Z = float32((query.Eye[1] - float64(float32(frame.Eye[1]))) / plot)
	}
	return shift
}

func groundImageAreas(f presentation.WorldFrame, h *terrain.Relief, images []terrain.CameraImage) []groundImageArea {
	areas, _ := projectGroundAreas(nil, f, h, images)
	return areas
}

func projectGroundAreas(previous []groundImageArea, f presentation.WorldFrame, h *terrain.Relief, images []terrain.CameraImage) ([]groundImageArea, bool) {
	return projectGroundFootprint(previous, f, h, images, false)
}

func imageAnchors(f presentation.WorldFrame, grid image.Point, plot, floor, ceiling float64, fringe bool) (visible, placed image.Rectangle) {
	if fringe {
		return f.TerrainPanAnchors(grid, plot, floor, ceiling)
	}
	visible = f.TerrainAnchors(grid, plot, floor, ceiling)
	return visible, visible
}

func projectGroundFootprint(previous []groundImageArea, f presentation.WorldFrame, h *terrain.Relief, images []terrain.CameraImage, fringe bool) ([]groundImageArea, bool) {
	floor, ceiling := h.CaptureHeightRange()
	plot := float64(h.PlotSize())
	var next []groundImageArea
	matched := 0
	visible := false
	for i, im := range images {
		base, placed := imageAnchors(im.Frame, h.PlotGrid(), plot, float64(floor), float64(ceiling), fringe)
		visible = visible || !base.Empty()
		keys := regionKeys(placed)
		if keys.Empty() {
			continue
		}
		area := groundImageArea{keys, cameraImageShift(f, im.Frame, plot)}
		if next == nil {
			if matched < len(previous) && previous[matched] == area {
				matched++
				continue
			}
			next = make([]groundImageArea, matched, matched+len(images)-i)
			copy(next, previous[:matched])
		}
		next = append(next, area)
	}

	if !visible {
		return nil, len(previous) == 0
	}
	if next != nil {
		return next, false
	}
	if matched == 0 {
		return nil, len(previous) == 0
	}
	return previous[:matched:matched], matched == len(previous)
}

func groundImageContains(areas []groundImageArea, key image.Point) bool {
	for _, a := range areas {
		if key.In(a.keys) {
			return true
		}
	}
	return false
}

func visitGroundPlacements(areas []groundImageArea, visit func(image.Point, []vec3) error) error {
	shifts := make([]vec3, 0, len(areas))
	for i, a := range areas {
		for y := a.keys.Min.Y; y < a.keys.Max.Y; y++ {
			for x := a.keys.Min.X; x < a.keys.Max.X; x++ {
				key := image.Pt(x, y)
				if groundImageContains(areas[:i], key) {
					continue
				}
				shifts = append(shifts[:0], a.shift)
				for _, other := range areas[i+1:] {
					if key.In(other.keys) {
						shifts = append(shifts, other.shift)
					}
				}
				if err := visit(key, shifts); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (p *groundRegion) place(l *Land, shifts []vec3) error {
	s := scene{w: l.window}
	if shifts[0] != p.shift {

		for i := range p.ground.parts {
			node := p.ground.parts[i].node
			s.set(node, "set_position", shifts[0])
			s.set(node, "force_update_transform")
		}
		if s.err != nil {
			return s.err
		}
		p.shift = shifts[0]
	}
	needed := shifts[1:]
	for len(p.copies) > len(needed) {
		last := len(p.copies) - 1
		l.window.destroySceneNode(p.copies[last].root)
		p.copies = p.copies[:last]
	}
	for i, shift := range needed {
		if i == len(p.copies) {
			root := s.add(l.units.port, "Node3D")
			p.copies = append(p.copies, groundCopy{root: root})
			for n, part := range p.ground.parts {
				node := s.add(root, "MeshInstance3D")
				s.copyProperty(part.node, "get_mesh", node, "set_mesh")
				s.set(node, "set_layer_mask", mappedGroundLayer)
				if n < len(p.grid) {
					s.set(node, "set_sorting_use_aabb_center", false)
					s.copyProperty(part.node, "get_sorting_offset", node, "set_sorting_offset")
				}
			}
			if s.err != nil {
				return s.err
			}
		}
		c := &p.copies[i]
		if c.shift != shift {
			s.set(c.root, "set_position", shift)

			for n := range p.ground.parts {
				s.set(s.child(c.root, n), "force_update_transform")
			}
			if s.err != nil {
				return s.err
			}
			c.shift = shift
		}
	}
	return s.err
}

func (p *groundRegion) release(w *Window) {
	for _, c := range p.copies {
		w.destroySceneNode(c.root)
	}
	p.copies = nil
	p.ground.release(w, true)
}
