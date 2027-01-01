//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc/theme"
	"fmt"
)

func (s *scene) addMenuScroll(viewport, content nodeRef, style theme.Style) error {
	v, err := s.newPixelScroll(viewport, content, style)
	if err != nil {
		return err
	}
	s.tree.menuScrolls = append(s.tree.menuScrolls, v)
	return nil
}

func (s *scene) newPixelScroll(viewport, content nodeRef, style theme.Style) (*tabSourceScroll, error) {
	metrics, err := style.ScrollPanelMetrics()
	if err != nil {
		return nil, err
	}
	if len(metrics.Inner) != 0 {
		return nil, fmt.Errorf("%s gives this scroll client a Panel background", style.Name)
	}
	return s.pixelScroll(viewport, content, style, metrics)
}

func (s *scene) pixelScroll(viewport, content nodeRef, style theme.Style, metrics theme.ScrollPanelMetrics) (*tabSourceScroll, error) {
	v := &tabSourceScroll{viewport: viewport, content: content, style: style}
	v.client = &tabScrollClient{owner: v, window: s.w, style: style, metrics: metrics, dirty: true}
	s.set(content, "set_h_size_flags", 3)
	s.set(content, "set_v_size_flags", 3)
	s.set(viewport, "set_follow_focus", false)
	return v, s.err
}

func (s *scene) refreshMenuScrolls() error {
	return s.refreshPixelScrolls(s.tree.menuScrolls)
}

func (s *scene) refreshPixelScrolls(scrolls []*tabSourceScroll) error {
	if s.tree.inputError != nil {
		return s.tree.inputError
	}
	for _, v := range scrolls {

		if v.client.popup != nil || s.integer(v.viewport, "is_visible_in_tree") == 0 {
			continue
		}
		c := v.client
		extent, err := scrollClientPixels(s.vector2(v.content, "get_combined_minimum_size"))
		if err != nil {
			return err
		}
		full := s.vector2(v.viewport, "get_size")
		if s.err != nil {
			return s.err
		}
		if extent[0] == 0 || extent[1] == 0 || full.X <= 0 || full.Y <= 0 {
			continue
		}
		if !c.configured {
			v.configureClient(s)
			if s.err != nil {
				return s.err
			}
		}

		if !c.ready || c.dirty || extent != v.extent || full.X != float32(c.full[0]) || full.Y != float32(c.full[1]) {
			plan, err := c.plan(s, v.viewport, extent)
			if err != nil {
				return fmt.Errorf("pixel ScrollPanel: %w", err)
			}
			c.project(s, v.viewport, plan)
			v.extent = extent
		}
		if err := v.observeScrollClient(s); err != nil {
			return err
		}
		if !c.validated || c.pendingOffset {
			continue
		}
		focus := s.focusOwner(v.viewport)
		if focus != v.menuFocus {
			v.menuFocus = focus
			if focus == nil || s.integer(v.content, "is_ancestor_of", focus) == 0 {
				continue
			}
			rect, client := s.observedRect(focus), s.observedRect(v.viewport)
			offset := c.offset
			for i := range offset {
				start := int32(rect[i] - client[i])
				end := start + int32(rect[i+2]) - c.client[i]
				if start < 0 {
					offset[i] += start
				} else if end > 0 {
					offset[i] += end
				}
				offset[i] = min(max(offset[i], 0), max(0, extent[i]-c.client[i]))
			}
			if offset != c.offset {
				if err := c.publishOffset(offset); err != nil {
					return err
				}
			}
		}
	}
	return s.err
}

func (t *DialogTree) releaseMenuScrolls(prior *DialogTree) error {
	if t == nil {
		return nil
	}
	if t.window.menuScrollOwner == t {
		t.window.menuScrollOwner = prior
	}
	for _, v := range t.menuScrolls {
		if err := v.client.closeChildren(t.window); err != nil {
			return err
		}
	}
	t.menuScrolls = nil
	return nil
}
