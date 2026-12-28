//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"runtime/cgo"
	"slices"
)

const (
	brushCell  = 32
	brushPitch = brushCell + 2
)

type brushTable struct {
	section gfc.BrushSection
	grids   []nodeRef
	columns int32
	scroll  *textListScroll
}

func (l *textListScroll) measureBrush(s *scene, full [2]int32) error {
	b, c := l.brush, l.client
	columns, count := b.section.Wrap(full[0], brushPitch)
	if int64(count)*brushPitch > int64(full[1]) {
		columns, count = b.section.Wrap(max(full[0]-c.metrics.Bars.Scroll[0], 0), brushPitch)
	}
	if columns != b.columns {
		b.columns = columns
		for _, grid := range b.grids {
			s.set(grid, "set_columns", int(columns))
		}
	}
	return l.measureGrid(s, full, count, brushPitch)
}

func (s *scene) mountBrushTable(rows nodeRef, key gfc.PaintTarget, style theme.Style, b *brushTable) {
	viewport := s.borrowedNode(rows, "get_parent")
	s.set(rows, "add_theme_constant_override", "separation", 0)
	s.set(viewport, "set_horizontal_scroll_mode", 3)
	s.set(viewport, "set_force_pass_scroll_events", false)
	if s.err != nil {
		return
	}
	b.scroll = &textListScroll{brush: b}
	if s.err = s.mountRowScroll(viewport, rows, style, b.scroll); s.err != nil {
		return
	}
	m := s.tree.tabMount
	if m.brushes == nil {
		m.brushes = make(map[gfc.PaintTarget]*brushTable)
	}
	m.brushes[key] = b
	if s.previous == nil || s.previous.tabMount == nil || !s.previous.frame.SameOwner(s.tree.frame) {
		return
	}
	old := s.previous.tabMount.brushes[key]
	if old == nil || len(old.section.Lists) != len(b.section.Lists) {
		return
	}
	for i, list := range old.section.Lists {
		if len(list.Items) != len(b.section.Lists[i].Items) {
			return
		}
	}
	b.scroll.restore = max(old.scroll.restore, old.scroll.client.offset[1])
}

func (s *scene) brushPage(parent nodeRef, dialog uint64, style theme.Style, section gfc.BrushSection, form bool, report *SceneReport, signal cgo.Handle) {
	if !slices.ContainsFunc(section.Lists, func(l gfc.BrushList) bool { return len(l.Items) > 0 }) {
		return
	}
	const width, pitch = brushCell, brushPitch
	fill, border := s.multiCellLayers(style, width, width)
	if s.err != nil {
		return
	}
	table := &brushTable{section: section}
	for listIndex, list := range section.Lists {
		if len(list.Items) == 0 {
			continue
		}
		grid := s.add(parent, "GridContainer")
		s.set(grid, "set_columns", min(len(list.Items), 10))
		table.grids = append(table.grids, grid)
		s.set(grid, "add_theme_constant_override", "h_separation", 0)
		s.set(grid, "add_theme_constant_override", "v_separation", 0)
		for i, item := range list.Items {
			button := s.add(grid, "Button")
			s.set(button, "set_flat", true)
			s.set(button, "set_custom_minimum_size", vec2{pitch, pitch})
			_, caption := screenCaption(item.Help, 0)
			s.set(button, "set_accessibility_name", caption)
			s.tree.staticTips.bindControlHelp(s, button, style, item.Help)
			s.paintMultiCell(button, item.Button, width, width, fill, border, report)
			if s.err != nil {
				return
			}
			if item.Checked {
				skin, e := style.MultiListBorderGlow(width, pitch)
				if e != nil {
					s.err = e
					return
				}
				paint, e := s.prepareCellPaint(button, skin, gfc.Rect{Width: pitch, Height: pitch}, report)
				if e != nil {
					s.err = e
					return
				}
				glow := brushGlow{paint: paint, phase: pulsePhase{present: skin.Present}}
				glow.phase.enable()
				if e = glow.advance(s, 0); e != nil {
					s.err = e
					return
				}
				m := s.tree.tabMount
				m.checkedBrushes = append(m.checkedBrushes, glow)
			}
			if signal != 0 {
				target := signal.Value().(*signalTarget)
				addr := gfc.CellAddress{Row: int32(listIndex), Ordinal: int32(i)}
				target.cells = append(target.cells, screenCellTarget{section.Node, addr})
				s.listen(button, dialog, -len(target.cells), "Button", signal)
			}
			report.Widgets++
		}
	}
	if !form {
		s.mountBrushTable(parent, gfc.PaintTarget{Owner: dialog, Index: section.Node}, style, table)
	}
}

type brushGlow struct {
	phase pulsePhase
	paint *multiCellPaint
}

func (b *brushGlow) advance(s *scene, dt float32) error {
	durations := [3]float32{.1, .6, .1}
	colors := [3][2][4]uint8{
		{{0, 0, 0, 255}, {128, 128, 0, 255}},
		{{255, 255, 0, 255}, {128, 128, 0, 255}},
		{{128, 128, 0, 255}, {0, 0, 0, 255}},
	}
	b.phase.advance(dt, durations)
	color, show := b.phase.sample(durations, colors)
	return b.paint.paintFactor(s, color, show)
}

func (v *tabSkin) fitTool(s *scene, d *gfc.Dialog, selected int) error {
	win := s.tree.tabMount.windows[v.id]
	if win.sized {
		return s.err
	}
	area := s.observedRect(win.parent)
	w, h := int(area[2]), int(area[3])
	if s.err != nil || w <= 0 || h <= 0 {
		return s.err
	}
	p, err := d.WindowStyle.DialogWindowPaint()
	if err != nil {
		return err
	}
	g, err := v.paint.Geometry(w, h, selected, v.measured)
	if err != nil {
		return err
	}
	var width, height int
	for i, content := range v.content {
		if b := s.tree.tabMount.brushes[gfc.PaintTarget{Owner: v.id, Index: d.Tool.Sections[i].Node}]; b != nil {
			columns, rows := b.section.Preferred()
			width, height = max(width, int(columns)*brushPitch), max(height, int(rows)*brushPitch)
			continue
		}
		extent, e := scrollClientPixels(s.vector2(content, "get_combined_minimum_size"))
		if e != nil {
			return e
		}
		width = max(width, int(extent[0]))
		height = max(height, int(extent[1]))
	}
	f := p.FrameMargin
	width = min(w, width+w-g.Client.Dx()+f[0]+f[2])
	height = min(h, height+h-g.Client.Dy()+f[1]+f[3]+p.BarHeight)
	size := s.observedRect(win.root)
	if int(size[2]) != width || int(size[3]) != height {
		s.set(win.root, "set_size", vec2{float32(width), float32(height)})
	}

	x, y := (w-width)/2, (h-height)/2
	if !d.Positioned && !win.placed && (int(size[0]-area[0]) != x || int(size[1]-area[1]) != y) {
		s.set(win.root, "set_position", vec2{float32(x), float32(y)})
	}
	return s.err
}
