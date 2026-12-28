//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"
	"math"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type textListScroll struct {
	tree                *DialogTree
	client              *tabScrollClient
	nodes               []nodeRef
	table               *tableView
	brush               *brushTable
	gridRows, gridPitch int32
	restore             int32
	rows                gfc.TableScrollRows
	position            gfc.TableScrollPosition
	bounds              gfc.TableScrollRange
	wheel               int32
	padding             int32
}

func (s *scene) mountTextListScroll(viewport, stack nodeRef, nodes []nodeRef, style theme.Style) error {
	l := &textListScroll{nodes: nodes}
	if err := s.mountRowScroll(viewport, stack, style, l); err != nil {
		return err
	}
	s.notice(stack, "sort_children", func() { l.client.dirty = true })
	return s.err
}

func (s *scene) mountRowScroll(viewport, stack nodeRef, style theme.Style, l *textListScroll) error {
	bars, err := style.TableScrollMetrics()
	if err != nil {
		return err
	}
	wheel, err := style.TableWheelRows()
	if err != nil {
		return err
	}
	owner := &tabSourceScroll{viewport: viewport, content: stack, style: style}
	l.tree, l.wheel = s.tree, wheel
	c := &tabScrollClient{owner: owner, window: s.w, style: style, metrics: theme.ScrollPanelMetrics{Table: style, Bars: bars}, dirty: true, list: l}
	owner.client, l.client = c, c
	s.tree.textListScrolls = append(s.tree.textListScrolls, l)
	owner.configureClient(s)
	if (l.table != nil || l.gridPitch != 0) && s.err == nil {
		s.set(c.bars[1], "set_clip_contents", true)
	}
	return s.err
}

func (l *textListScroll) measureGrid(s *scene, full [2]int32, count, pitch int32) error {
	height, err := gfc.UniformTableScrollExtent(int64(count), int64(pitch), int64(full[1]))
	if err != nil {
		return err
	}
	rows := gfc.TableScrollRows{Client: full[1], Heights: make([]int32, count)}
	for i := range rows.Heights {
		rows.Heights[i] = pitch
	}
	bounds, err := rows.Range()
	if err != nil {
		return err
	}
	if height != l.padding {
		l.padding = height
		s.set(l.client.owner.content, "set_custom_minimum_size", vec2{0, float32(height)})
	}
	l.setRows(full, rows, bounds)
	return s.err
}

func (l *textListScroll) measure(s *scene, full [2]int32) error {
	if v := l.table; v != nil {

		g := v.geometry
		g.pageHeight = int(full[1])
		rows, err := v.scrollRows(g, false)
		if err != nil {
			return err
		}
		bounds, err := rows.Range()
		if err != nil {
			return err
		}

		var height int32
		if v.widget.Table.Rows > 0 {
			height, err = gfc.UniformTableScrollExtent(int64(v.widget.Table.Rows), int64(g.rowHeight), int64(full[1]))
			if err != nil {
				return err
			}
		}
		if int(height) != v.contentHeight {
			v.contentHeight = int(height)
			s.set(l.client.owner.content, "set_custom_minimum_size", vec2{0, float32(height)})
		}
		l.setRows(full, rows, bounds)
		return s.err
	}
	if l.brush != nil {
		return l.measureBrush(s, full)
	}
	if l.gridPitch != 0 {
		return l.measureGrid(s, full, l.gridRows, l.gridPitch)
	}
	c := l.client
	rows := gfc.TableScrollRows{Client: full[1], Heights: make([]int32, len(l.nodes))}
	for i, node := range l.nodes {
		size, err := scrollClientPixels(s.vector2(node, "get_size"))
		if err != nil {
			return err
		}
		if size[1] == 0 {
			return s.err
		}
		rows.Heights[i] = size[1]
	}
	bounds, err := rows.Range()
	if err != nil {
		return err
	}
	padded := int64(bounds.Maximum) + int64(full[1])
	if padded > math.MaxInt32 {
		return fmt.Errorf("ListBox exceeds signed scroll geometry")
	}
	height := int32(0)
	if bounds.Maximum > 0 {
		height = int32(padded)
	}
	if height != l.padding {
		l.padding = height
		s.set(c.owner.content, "set_custom_minimum_size", vec2{0, float32(height)})
	}
	l.setRows(full, rows, bounds)
	return s.err
}

func (l *textListScroll) setRows(full [2]int32, rows gfc.TableScrollRows, bounds gfc.TableScrollRange) {
	c := l.client
	l.rows, l.bounds = rows, bounds
	c.full = full
	c.client = full
	c.owner.extent = [2]int32{full[0], bounds.Full + 1}
	c.presence.Vertical = bounds.Maximum > 0
	if c.presence.Vertical {
		c.client[0] -= c.metrics.Bars.Scroll[0]
	}
	c.dirty = false
	c.validated = false
}

func (l *textListScroll) refresh(s *scene) error {
	c := l.client
	b := c.presentation[1]
	if c.current() == nil || s.integer(c.owner.viewport, "is_visible_in_tree") == 0 {
		c.validated = false
		return s.err
	}
	if c.dirty {
		full, err := scrollClientPixels(s.vector2(c.owner.viewport, "get_size"))
		if err != nil {
			return err
		}
		if full[0] == 0 || full[1] == 0 {
			return s.err
		}
		if err = l.measure(s, full); err != nil || c.dirty {
			return err
		}
	}
	if !c.presence.Vertical || s.integer(c.bars[1], "is_visible_in_tree") == 0 {
		b.visible = false
		c.validated = false
		return s.err
	}
	actual, err := scrollClientPixels(s.vector2(c.bars[1], "get_size"))
	if err != nil {
		return err
	}
	if actual != [2]int32{c.metrics.Bars.Scroll[0], c.client[1]} || s.real(c.bars[1], "get_max")-s.real(c.bars[1], "get_page") != float64(l.bounds.Maximum) {

		c.validated = false
		return s.err
	}
	if l.restore > 0 {
		s.set(c.owner.viewport, "set_v_scroll", int(min(l.restore, l.bounds.Maximum)))
		l.restore = 0
	}
	offset := int32(s.integer(c.owner.viewport, "get_v_scroll"))
	if c.validated && offset == c.offset[1] && b.visible {
		return s.err
	}
	if !c.validated || offset != c.offset[1] {
		l.position, err = l.rows.AtOffset(offset)
		if err != nil {
			return err
		}
		c.offset[1] = offset
		b.ready = false
	}
	c.ready, c.validated = true, true
	owned := c.scene()
	return b.refresh(&owned)
}

func (l *textListScroll) publish(r gfc.ScrollRange, p gfc.TableScrollPosition) error {
	c := l.client
	l.position = p
	c.presentation[1].rangeState = r
	if err := c.publishOffset([2]int32{0, p.Offset}); err != nil {
		return err
	}
	s := c.scene()
	return c.presentation[1].refresh(&s)
}

func (l *textListScroll) command(command uint32, r gfc.ScrollRange) error {
	out, err := l.rows.Command(l.position, tableBarCommand(command), l.wheel)
	if err != nil {
		return err
	}
	if out.SyncRange {
		if err = r.SetValue(out.Position.Offset); err != nil {
			return err
		}
	}
	return l.publish(r, out.Position)
}
func (l *textListScroll) track(r gfc.ScrollRange, raw int32) error {
	position, err := l.rows.FromRange(l.position, raw)
	if err != nil {
		return err
	}
	return l.publish(r, position)
}
