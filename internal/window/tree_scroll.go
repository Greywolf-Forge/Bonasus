//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"math"

	"bonasusx5/internal/gfc/theme"
)

type treeScrollRange struct {
	page      [2]int32
	rowHeight int32
	surfaces  [2]nodeRef
	placed    [2][4]float32
}

func (s *scene) mountTreeScroll(clip, tree nodeRef, style theme.Style, bars theme.TableScrollMetrics, height int32) {
	v := &tabSourceScroll{viewport: tree, content: clip, style: style}
	v.client = &tabScrollClient{owner: v, window: s.w, style: style, metrics: theme.ScrollPanelMetrics{Table: style, Bars: bars}, treeRange: &treeScrollRange{rowHeight: height}}
	s.tree.menuScrolls = append(s.tree.menuScrolls, v)
	v.configureClient(s)
}

func (c *tabScrollClient) refreshTreeScroll() error {
	if c.current() == nil {
		return nil
	}
	if err := c.check(); err != nil {
		return err
	}
	s := scene{w: c.window, tree: c.current()}
	client, err := scrollClientPixels(s.vector2(c.owner.viewport, "get_size"))
	if err != nil {
		return err
	}
	origin := s.observedRect(s.tree.root)
	for axis, bar := range c.bars {
		b := c.presentation[axis]
		visible := s.integer(bar, "is_visible_in_tree") != 0
		if axis == 0 {
			c.presence.Horizontal = visible
		} else {
			c.presence.Vertical = visible
		}
		surface := c.treeRange.surfaces[axis]
		if !visible {
			if b.visible {
				s.set(surface, "hide")
			}
			b.visible = false
			continue
		}
		box := s.observedRect(bar)
		box[0] -= origin[0]
		box[1] -= origin[1]
		if !b.visible || c.treeRange.placed[axis] != box {
			s.set(surface, "set_position", vec2{box[0], box[1]})
			s.set(surface, "set_size", vec2{box[2], box[3]})
			s.set(surface, "show")
			c.treeRange.placed[axis] = box
		}
		client[1-axis] = max(0, client[1-axis]-c.metrics.Bars.Scroll[1-axis])
		size, err := scrollClientPixels(s.vector2(bar, "get_size"))
		if err != nil {
			return err
		}
		if size[axis] == 0 {
			s.set(surface, "hide")
			b.visible = false
			continue
		}
		if size[1-axis] != c.metrics.Bars.Scroll[1-axis] {
			return fmt.Errorf("Tree scrollbar %d width %d want %d", axis, size[1-axis], c.metrics.Bars.Scroll[1-axis])
		}
		total, page, value := s.real(bar, "get_max"), s.real(bar, "get_page"), s.real(bar, "get_value")
		if s.err != nil {
			return s.err
		}
		if !(total >= 0 && total <= math.MaxInt32 && page > 0 && page <= total && value >= 0 && value <= total-page) || math.Trunc(total) != total || math.Trunc(page) != page {
			return fmt.Errorf("Tree scrollbar %d outside range %v/%v/%v", axis, value, page, total)
		}
		if b.visible && b.ready && c.client[axis] == size[axis] && c.owner.extent[axis] == int32(total) && c.treeRange.page[axis] == int32(page) && c.offset[axis] == int32(value) {
			continue
		}
		c.client[axis], c.owner.extent[axis], c.treeRange.page[axis] = size[axis], int32(total), int32(page)
		c.offset[axis] = int32(value)
		owned := c.scene()
		if err = b.refresh(&owned); err != nil {
			return err
		}
	}
	clipSize := vec2{float32(client[0]), float32(client[1])}
	if s.vector2(c.owner.content, "get_size") != clipSize {
		s.set(c.owner.content, "set_size", clipSize)
	}
	c.ready, c.validated = s.err == nil, s.err == nil
	return s.err
}

func (b *tabScrollBar) treeCommand(command, count uint32) error {
	c := b.client
	var line int32
	if b.axis == 1 {
		line = c.treeRange.rowHeight
	}
	return b.rowCommand(command, count, line, c.treeRange.page[b.axis])
}
func (b *tabScrollBar) rowCommand(command, count uint32, line, page int32) error {
	c := b.client
	if command == 7 || command == 8 {
		command -= 6
	}
	r := b.rangeState
	changed, err := r.Command(command, count, line, page)
	if err != nil || !changed {
		return err
	}
	b.rangeState = r
	next := c.offset
	next[b.axis] = r.Value
	if err = c.publishOffset(next); err != nil {
		return err
	}
	s := c.scene()
	return b.refresh(&s)
}
