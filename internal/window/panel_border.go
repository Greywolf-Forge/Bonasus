//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"image"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

func borderClip(pieces []image.Rectangle, cut image.Rectangle) []image.Rectangle {
	var result []image.Rectangle
	for _, r := range pieces {
		c := cut.Intersect(r)
		if c.Empty() {
			result = append(result, r)
			continue
		}
		for _, part := range []image.Rectangle{
			{Min: r.Min, Max: image.Pt(r.Max.X, c.Min.Y)},
			{Min: image.Pt(r.Min.X, c.Max.Y), Max: r.Max},
			{Min: image.Pt(r.Min.X, c.Min.Y), Max: image.Pt(c.Min.X, c.Max.Y)},
			{Min: image.Pt(c.Max.X, c.Min.Y), Max: image.Pt(r.Max.X, c.Max.Y)},
		} {
			if !part.Empty() {
				result = append(result, part)
			}
		}
	}
	return result
}

func (s *scene) paintPanelBorder(root nodeRef, v gfc.ScreenWidget, g theme.PanelTitleGeometry, tw, th int, state string, report *SceneReport) error {
	return s.paintBorder(root, v.Name, int(v.Rect.Width), int(v.Rect.Height), g, tw, th, state, report)
}

func (s *scene) paintBorder(root nodeRef, name string, width, height int, g theme.PanelTitleGeometry, tw, th int, state string, report *SceneReport) error {
	passes, e := g.BorderPasses(width, height, tw, th, state)
	if e != nil {
		report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s border: %v", name, e))
		return nil
	}
	rect := func(r image.Rectangle) gfc.Rect {
		return gfc.Rect{X: int32(r.Min.X), Y: int32(r.Min.Y), Width: int32(r.Dx()), Height: int32(r.Dy())}
	}
	for _, pass := range passes {
		plans, why, e := s.planLayers(pass.Layers, pass.Bounds.Dx(), pass.Bounds.Dy(), 0)
		if e != nil {
			return e
		}
		if why != "" {
			report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s border: %s", name, why))
			continue
		}

		var painted image.Rectangle
		for _, p := range plans {
			r := p.dest
			lo := image.Pt(int(r.X), int(r.Y)).Add(pass.Bounds.Min)
			painted = painted.Union(image.Rectangle{Min: lo, Max: lo.Add(image.Pt(int(r.Width), int(r.Height)))})
		}
		pieces := []image.Rectangle{painted.Intersect(image.Rect(0, 0, width, height))}
		for _, cut := range pass.Cuts {
			pieces = borderClip(pieces, cut)
		}
		for _, piece := range pieces {
			if piece.Empty() {
				continue
			}
			clip := s.add(root, "Control")
			s.set(clip, "set_mouse_filter", 2)
			s.set(clip, "set_clip_contents", true)
			s.place(clip, rect(piece))
			node, e := s.paintLayers(clip, plans, report)
			if e != nil {
				return e
			}
			s.place(node, rect(pass.Bounds.Sub(piece.Min)))
		}
	}
	return s.err
}
