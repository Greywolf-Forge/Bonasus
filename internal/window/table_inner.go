//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type tableInnerVisual struct {
	ref                        gfc.ActivityRef
	style                      theme.Style
	activity, paintedActivity  theme.TableActivity
	disabled                   bool
	pending                    string
	root, scroll, content, art nodeRef
	layers                     []theme.PanelLayer
	borders                    [2]theme.PanelTitleGeometry
	outer                      gfc.Rect
	name                       string
	dirty                      bool
	rect                       gfc.Rect
	report                     SceneReport
}

func (s *scene) drawTableInnerBackground(root, scroll, content nodeRef, style theme.Style, name string, disabled bool, report *SceneReport) error {
	return s.drawOwnedTableInnerBackground(root, scroll, content, style, name, disabled, report, s.screenTableOwner(), gfc.ActivityRef{})
}
func (s *scene) drawOwnedTableInnerBackground(root, scroll, content nodeRef, style theme.Style, name string, disabled bool, report *SceneReport, owner tableOwner, ref gfc.ActivityRef) error {
	layers, pending, err := style.TableInnerLayers(disabled)
	if err != nil {
		return err
	}

	var borders [2]theme.PanelTitleGeometry
	if !disabled {
		borders, err = style.TableBorders()
		if err != nil {
			return err
		}
	}
	if pending == "" && len(layers) == 0 && borders[0].Border.Name == "" && borders[1].Border.Name == "" {
		return nil
	}
	inner := &tableInnerVisual{ref: ref, style: style, disabled: disabled, pending: pending, root: root, scroll: scroll, content: content, layers: layers, borders: borders, name: name, dirty: true}
	if pending != "" {
		inner.report.PendingGraphics = append(inner.report.PendingGraphics, name+": "+pending)
	}
	owner.keepInner(inner)
	dirty := func(*scene) error { inner.dirty = true; return nil }
	owner.observe(s, root, "resized", dirty)
	owner.observe(s, content, "resized", dirty)
	owner.observe(s, scroll, "resized", dirty)

	owner.observe(s, scroll, "sort_children", func(view *scene) error {
		return inner.refresh(view)
	})
	return s.err
}

func (t *tableInnerVisual) refresh(s *scene) error {
	if !t.dirty {
		return nil
	}
	if s.integer(t.root, "is_visible_in_tree") == 0 {
		return s.err
	}
	root, scroll, content := s.observedRect(t.root), s.observedRect(t.scroll), s.observedRect(t.content)
	if s.err != nil {
		return s.err
	}

	rect := gfc.Rect{X: int32(scroll[0] - root[0]), Y: int32(scroll[1] - root[1]), Width: int32(max(float32(0), min(scroll[2], content[2]))), Height: int32(max(float32(0), scroll[3]))}
	t.dirty = false
	outer := gfc.Rect{Width: int32(root[2]), Height: int32(root[3])}
	if t.activity == t.paintedActivity && rect == t.rect && outer == t.outer {
		return nil
	}
	if outer.Width <= 0 || outer.Height <= 0 {
		if err := s.w.destroySceneNode(t.art); err != nil {
			return err
		}
		t.art, t.rect, t.outer, t.report = nil, rect, outer, SceneReport{}
		return nil
	}
	var plans []themeDraw
	var pending string
	var err error
	if rect.Width > 0 && rect.Height > 0 {
		plans, pending, err = s.planLayers(t.layers, int(rect.Width), int(rect.Height), 0)
	}
	if err != nil {
		return fmt.Errorf("table %s inner: %w", t.name, err)
	}
	var report SceneReport
	if t.pending != "" {
		report.PendingGraphics = append(report.PendingGraphics, t.name+": "+t.pending)
	}
	if pending != "" {
		report.PendingGraphics = append(report.PendingGraphics, t.name+": "+pending)
	}
	art := s.add(t.root, "Control")
	s.set(art, "set_mouse_filter", 2)
	s.place(art, outer)
	s.set(art, "set_clip_contents", true)
	if len(plans) > 0 {
		fill, e := s.paintLayers(art, plans, &report)
		if e != nil {
			return fmt.Errorf("table %s inner: %w", t.name, e)
		}
		s.place(fill, rect)
		s.set(fill, "set_clip_contents", true)
	}
	if err := s.paintTableBorders(art, t.name, outer, rect, t.borders, &report); err != nil {
		return err
	}
	s.set(t.root, "move_child", art, 0)
	if s.err != nil {
		return s.err
	}
	if err := s.w.destroySceneNode(t.art); err != nil {
		return err
	}
	t.paintedActivity = t.activity
	t.art, t.rect, t.outer, t.report = art, rect, outer, report
	return nil
}

func (s *scene) paintTableBorders(art nodeRef, name string, outer, rect gfc.Rect, borders [2]theme.PanelTitleGeometry, report *SceneReport) error {

	for index, g := range borders {
		if g.Border.Name == "" || g.EmptyBorder {
			continue
		}
		target := outer
		if index == 1 {
			target = rect
			left, top := int32(g.Margin[0]+g.Extra[0]), int32(g.Margin[1]+g.Extra[1])
			target.X -= left
			target.Y -= top
			target.Width += left + int32(g.Margin[2]+g.Extra[2])
			target.Height += top + int32(g.Margin[3]+g.Extra[3])
		}
		if target.Width <= 0 || target.Height <= 0 {
			continue
		}
		child := s.add(art, "Control")
		s.set(child, "set_mouse_filter", 2)
		s.place(child, target)
		if err := s.paintBorder(child, name, int(target.Width), int(target.Height), g, 0, 0, "Default", report); err != nil {
			return err
		}
	}
	return s.err
}
