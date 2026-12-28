//go:build libgodot && linux && amd64 && cgo

package window

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math"
	"runtime/cgo"
	"slices"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type tableSlot struct {
	node     nodeRef
	rect     gfc.Rect
	id       uint64
	view     *tableView
	position gfc.TablePosition
}

func (s *scene) tableLabel(parent nodeRef, face *titleFont) nodeRef {
	var label nodeRef
	if face != nil {
		label = s.titleLabel(parent, &face.face)
		s.set(label, "set_fit_content", false)
	} else {
		label = s.add(parent, "RichTextLabel")
		s.set(label, "set_mouse_filter", 2)
		s.set(label, "set_scroll_active", false)
		s.set(label, "set_use_bbcode", true)
		s.set(label, "set_autowrap_mode", 0)
	}
	s.set(label, "set_vertical_alignment", 1)
	return label
}

type tableColumnLayout struct {
	cells   []gfc.TablePosition
	widths  map[int32]int32
	unknown map[int32]bool
	font    func(bool) (*titleFont, error)
}

func (s *scene) tableCellFonts(v gfc.ScreenWidget, report *SceneReport) func(bool) (*titleFont, error) {
	fonts := map[bool]*titleFont{}
	return func(selected bool) (*titleFont, error) {
		if f, ok := fonts[selected]; ok {
			return f, nil
		}
		face, err := v.NamedStyle.TableCellFont(selected)
		if err != nil {
			return nil, err
		}
		var f *titleFont
		if face.Family != "" {
			f, err = s.w.titleFont(face)
			if err != nil {
				return nil, err
			}
		} else if report != nil {
			report.PendingGraphics = append(report.PendingGraphics, v.Name+": built-in GTable cell font")
		}
		fonts[selected] = f
		return f, nil
	}
}

func (s *scene) tableColumns(v gfc.ScreenWidget, m theme.TableMetrics, report *SceneReport, query tableControlQuery) (layout tableColumnLayout, err error) {
	t := v.Table
	cells := slices.SortedFunc(maps.Keys(t.Cells), func(a, b gfc.TablePosition) int {
		if n := cmp.Compare(a.Row, b.Row); n != 0 {
			return n
		}
		return cmp.Compare(a.Column, b.Column)
	})
	fontForState := s.tableCellFonts(v, report)
	if t.Sizing.ColumnMode == gfc.TableColumnsWeighted {
		return tableColumnLayout{cells: cells, widths: map[int32]int32{}, unknown: map[int32]bool{}, font: fontForState}, nil
	}

	widths := make(map[int32]int32, len(t.Column))
	unknown := map[int32]bool{}
	for col, desc := range t.Column {
		if col < t.Columns {
			widths[col] = desc.Width
		}
	}
	for _, pos := range cells {
		cell := t.Cells[pos]
		if cell.Art != "" && (t.ImageWidth < 0 || t.ImageHeight < 0) {
			return layout, fmt.Errorf("unresolved signed image extent for table %s", v.Name)
		}
		if t.Column[pos.Column].HasWidth || unknown[pos.Column] {
			continue
		}
		widths[pos.Column] = max(0, widths[pos.Column])

		if cell.Kind == gfc.TableControl {
			if query == nil {
				unknown[pos.Column] = true
				continue
			}
			size, err := query(cell)
			if err != nil {
				return layout, err
			}
			if size.X < 0 || size.Y < 0 || size.X > math.MaxInt32 || size.Y > math.MaxInt32 {
				return layout, fmt.Errorf("invalid table child preferred extent %v", size)
			}
			widths[pos.Column] = max(widths[pos.Column], int32(size.X))
			continue
		}
		width := int64(m.Content[0]) + int64(m.Content[2])
		if cell.Art != "" {
			info, err := s.attachButtonArt(nil, cell.Art)
			if err != nil {
				return layout, err
			}
			iw := int64(t.ImageWidth)
			if iw == 0 {
				iw = int64(info.naturalImageSize()[0])
			}
			width += iw
		}
		_, images, plain, err := richCaptionParts(cell.Text)
		if err != nil {
			return layout, err
		}

		if plain != "" || len(images) != 0 {
			font, err := fontForState(false)
			if err != nil {
				return layout, fmt.Errorf("table %s intrinsic font: %w", v.Name, err)
			}
			if font == nil {
				unknown[pos.Column] = true
				continue
			}
			s.setFaceCaption(font.probe, cellCaption(cell), 1, v.NamedStyle)
			width += int64(s.integer(font.probe, "get_content_width")) + int64(m.Text[0]) + int64(m.Text[2]) + int64(m.ItemSpace)
			if s.err != nil {
				return layout, s.err
			}
		}
		if width > math.MaxInt32 {
			return layout, fmt.Errorf("table %s intrinsic cell exceeds native coordinates", v.Name)
		}
		widths[pos.Column] = int32(max(int64(widths[pos.Column]), width))
	}
	return tableColumnLayout{cells: cells, widths: widths, unknown: unknown, font: fontForState}, nil
}

func (s *scene) drawTable(parent nodeRef, scr gfc.Screen, widget int, v gfc.ScreenWidget, report *SceneReport, slots map[uint64]tableSlot, signal cgo.Handle) nodeRef {
	built := s.buildTable(parent, v, report, s.screenTableSource(scr, widget, v, signal))
	if built == nil {
		return nil
	}

	if s.err == nil && !v.Table.Simple {
		s.err = s.mountRowScroll(built.scroll, built.content, v.NamedStyle, &textListScroll{table: built})
	}
	for pos, slot := range built.slots {
		slots[v.Table.Cells[pos].Control] = slot
	}
	return built.root
}

func (s *scene) buildTable(parent nodeRef, v gfc.ScreenWidget, report *SceneReport, source tableSource) *tableView {
	t := v.Table
	if t == nil || t.Sizing.ColumnMode != gfc.TableColumnsIntrinsic && t.Sizing.ColumnMode != gfc.TableColumnsWeighted {
		s.err = fmt.Errorf("table column sizing mode is not bound")
		return nil
	}
	if t.Sizing.ColumnMode == gfc.TableColumnsWeighted {
		if t.Header || t.Simple {
			s.err = fmt.Errorf("weighted native Table header/SimpleTable reflow is not bound")
			return nil
		}
		for _, cell := range t.Cells {
			if cell.Kind != gfc.TableControl {
				s.err = fmt.Errorf("weighted native Table needs embedded control cells")
				return nil
			}
		}
	}
	if source.screen == nil {
		if t.Simple || t.Header {
			s.err = fmt.Errorf("native Table needs the existing SDK binding for headers or SimpleTable")
			return nil
		}
		for _, cell := range t.Cells {
			if cell.Kind != gfc.TableControl {
				s.err = fmt.Errorf("native Table requires an actual embedded control")
				return nil
			}
		}
	}
	var signal cgo.Handle
	if source.screen != nil {
		signal = source.screen.signal
	}
	m, e := v.NamedStyle.TableMetrics()
	if e != nil {
		s.err = fmt.Errorf("table %s: %w", v.Name, e)
		return nil
	}
	switch t.Sizing.RowMode {
	case gfc.TableRowsTheme:

	case gfc.TableRowsFirstRow:
		pitch, _, err := t.RowExtents(int32(m.RowHeight), tableChildHeight(t, source.query))
		if err != nil {
			s.err = err
			return nil
		}
		m.RowHeight = int(pitch)
	default:
		s.err = fmt.Errorf("table row sizing mode is not bound")
		return nil
	}
	columns, err := s.tableColumns(v, m, report, source.query)
	if err != nil {
		s.err = err
		return nil
	}
	viewport := tableViewport(v, m, int(v.Rect.Width), int(v.Rect.Height))
	geometry, err := resolveTableGeometry(v, m, columns, viewport, int(viewport.Width))
	if err != nil {
		s.err = err
		return nil
	}
	root := s.add(parent, "Control")
	view := &tableView{root: root, slots: make(map[gfc.TablePosition]tableSlot), children: make(map[gfc.TablePosition]uint64), source: source, widget: v, metrics: m, columns: columns, geometry: geometry, rootSize: vec2{float32(v.Rect.Width), float32(v.Rect.Height)}, contentHeight: geometry.contentHeight}
	s.set(root, "set_clip_contents", true)
	s.set(root, "set_mouse_filter", 1)
	vGrid, hGrid := t.Grid(m.VGrid, m.HGrid)
	w := max(0, int(v.Rect.Width)-m.Border[0]-m.Border[2])
	h := max(0, int(v.Rect.Height)-m.Border[1]-m.Border[3])
	header := 0
	if t.Header {
		header = m.HeaderHeight
	}
	scroll := s.add(root, "ScrollContainer")
	s.set(scroll, "set_horizontal_scroll_mode", 0)
	s.set(scroll, "set_force_pass_scroll_events", false)
	s.place(scroll, gfc.Rect{X: int32(m.Border[0]), Y: int32(min(math.MaxInt32, m.Border[1]+header)), Width: int32(w), Height: int32(max(0, h-header))})
	content := s.add(scroll, "Control")
	view.scroll, view.content = scroll, content
	view.rootID, view.parentID = uint64(s.integer(root, "get_instance_id")), uint64(s.integer(parent, "get_instance_id"))
	view.scrollID, view.contentID = uint64(s.integer(scroll, "get_instance_id")), uint64(s.integer(content, "get_instance_id"))
	s.set(content, "set_mouse_filter", 1)
	s.set(content, "set_clip_contents", true)
	contentHeight := int64(geometry.contentHeight)
	s.set(content, "set_custom_minimum_size", vec2{0, float32(contentHeight)})
	s.set(content, "set_h_size_flags", 3)
	if err := s.drawOwnedTableInnerBackground(root, scroll, content, v.NamedStyle, v.Name, v.Disabled, report, source.owner, view.activityRef()); err != nil {
		s.err = fmt.Errorf("table %s inner: %w", v.Name, err)
		return view
	}
	selection := &t.Selection
	old := source.scroll(s, scroll, v, geometry)
	if t.Simple && t.Columns > 0 && t.Rows > 0 {
		report.PendingGraphics = append(report.PendingGraphics, v.Name+": SimpleTable cell skin requires Table activity and per-cell rollover")
	}
	var plainHeader, orderedHeader theme.Style
	if t.Header {
		plainHeader, e = v.NamedStyle.TableHeaderButton(false, false)
		if e != nil {
			s.err = fmt.Errorf("table %s header: %w", v.Name, e)
			return view
		}
		orderedHeader = plainHeader
		if t.SortEnabled && t.HasSort {
			orderedHeader, e = v.NamedStyle.TableHeaderButton(true, t.Ascending)
			if e != nil {
				s.err = fmt.Errorf("table %s ordered header: %w", v.Name, e)
				return view
			}
		}
	}
	inks := tableInks{}
	widths, unknown, cells, fontForState := geometry.widths, columns.unknown, columns.cells, columns.font
	origin := map[int32]int{}
	var hit simpleTableHit
	x := 0
	for _, col := range slices.Sorted(maps.Keys(widths)) {
		desc := t.Column[col]
		if unknown[col] {
			break
		}
		width := widths[col]
		if int(width) > math.MaxInt32-x {
			s.err = fmt.Errorf("table %s exceeds native column coordinates", v.Name)
			return view
		}
		origin[col] = x
		if t.Header && x < w && width > 0 {
			headerRect := gfc.Rect{X: int32(x + m.Border[0]), Y: int32(m.Border[1]), Width: width, Height: int32(header)}
			button := s.add(root, "Button")
			s.set(button, "set_flat", true)
			s.set(button, "set_clip_contents", true)
			s.place(button, headerRect)
			style := plainHeader
			if t.SortEnabled && t.HasSort && t.SortColumn == col {
				style = orderedHeader
			}
			if err := s.drawTableHeader(button, style, desc.Heading, desc.Right, v.Name, report); err != nil {
				s.err = fmt.Errorf("table %s header column %d: %w", v.Name, col, err)
				return view
			}
			if v.Disabled {
				s.set(button, "set_disabled", true)
			}
			if !t.SortEnabled {
				s.set(button, "set_mouse_filter", 2)
				s.set(button, "set_focus_mode", 0)
			} else if signal != 0 {
				target := signal.Value().(*signalTarget)
				target.cells = append(target.cells, screenCellTarget{source.screen.widget, gfc.CellAddress{Row: -1, Ordinal: col}})
				s.listen(button, source.screen.screen.Handle(), -len(target.cells), "Button", signal)
			}
		}
		x += int(width)
		if t.Simple && width > 0 {
			hit.columns = append(hit.columns, simpleColumn{end: x, index: col})
		}
	}

	var paintEdges [][2]uint64
	decor, grid, rows, decorationReport, err := view.prepareDecoration(s, geometry, old.y, &paintEdges)
	if err != nil {
		cleanup := scene{w: s.w}
		if len(paintEdges) > 0 {
			if n := cleanup.objectByID(paintEdges[0][0]); n != nil {
				s.w.destroySceneNode(n)
			}
		}
		s.err = errors.Join(err, cleanup.err)
		return view
	}
	if decor != nil {
		s.set(content, "add_child", decor)
		paintEdges[0][1] = view.contentID
		if err = s.checkTablePaint(paintEdges); err != nil {
			s.err = err
			return view
		}
		view.decorID = uint64(s.integer(decor, "get_instance_id"))
	}
	view.decor, view.gridRefresh, view.rowRefresh, view.decorReport = decor, grid, rows, decorationReport
	view.decorEdges = paintEdges

	if t.Simple && signal != 0 && !v.Disabled && !v.SelectionDisabled {
		hit.rows = geometry.rows
		hit.input = gfc.Input{Dialog: source.screen.screen.Handle(), Control: source.screen.widget}
		if s.tree.simpleTables == nil {
			s.tree.simpleTables = make(map[nodeRef]simpleTableHit)
		}
		s.tree.simpleTables[content] = hit
		signal.Value().(*signalTarget).tree = s.tree
		if err := s.w.listenControl(content, signal); err != nil {
			s.err = err
			return view
		}
	}
	for _, pos := range cells {
		top, height := geometry.rows.Row(int(pos.Row))
		cell := t.Cells[pos]
		left, ok := origin[pos.Column]
		desc := t.Column[pos.Column]
		width := widths[pos.Column]
		if cell.Kind == gfc.TableControl {
			box := s.add(content, "Control")
			s.set(box, "set_mouse_filter", 2)
			s.set(box, "set_clip_contents", true)
			s.set(box, "set_visible", ok && left < w && width > 0)
			r := gfc.Rect{Width: width, Height: int32(height)}
			if vGrid {
				r.Width = max(0, r.Width-1)
			}
			if hGrid {
				r.Height = max(0, r.Height-1)
			}
			s.place(box, gfc.Rect{X: int32(left), Y: int32(top), Width: r.Width, Height: r.Height})
			view.slots[pos] = tableSlot{node: box, rect: r, id: uint64(s.integer(box, "get_instance_id")), view: view, position: pos}
			if !ok {
				report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s: intrinsic width for column %d", v.Name, pos.Column))
			}
			continue
		}
		if !ok {
			report.PendingGraphics = append(report.PendingGraphics, fmt.Sprintf("%s: intrinsic width for column %d", v.Name, pos.Column))
			continue
		}
		if left >= w || width == 0 {
			continue
		}
		kind := "Control"
		interactive := !t.Simple && cell.Kind != gfc.TableControl && signal != 0
		if interactive {
			kind = "TextureButton"
		}
		box := s.add(content, kind)
		if t.Simple {
			s.set(box, "set_mouse_filter", 2)
		} else {
			s.set(box, "set_mouse_filter", 1)
		}
		s.set(box, "set_clip_contents", true)
		s.place(box, gfc.Rect{X: int32(left), Y: int32(top), Width: width, Height: int32(height)})

		align := int32(1)
		switch {
		case cell.Justify&1 != 0:
		case cell.Justify&2 != 0:
			align = 2
		case cell.Justify&4 != 0:
			align = 4
		case desc.Right:
			align = 2
		}
		_, plain := screenCaption(cell.Text, align)
		if interactive {
			s.set(box, "set_accessibility_name", plain)
			target := signal.Value().(*signalTarget)
			target.cells = append(target.cells, screenCellTarget{source.screen.widget, gfc.CellAddress{Row: pos.Row, Ordinal: pos.Column}})
			s.listenCell(box, root, source.screen.screen.Handle(), -len(target.cells), signal)
		}
		cw := max(0, int(width)-m.Content[0]-m.Content[2])
		ch := max(0, height-m.Content[1]-m.Content[3])
		textLeft := m.Content[0] + m.Text[0]
		textRight := int(width) - m.Content[2] - m.Text[2]
		var icon nodeRef
		var iconRect gfc.Rect
		if cell.Art != "" {
			icon = s.add(box, "TextureRect")
			s.set(icon, "set_mouse_filter", 2)
			s.set(icon, "set_expand_mode", 1)
			s.set(icon, "set_stretch_mode", 0)
			info, e := s.attachButtonArt(icon, cell.Art)
			if e != nil {
				s.err = e
				return view
			}
			report.Textures = append(report.Textures, info)
			natural := info.naturalImageSize()
			iw, ih := int(t.ImageWidth), int(t.ImageHeight)
			if iw == 0 {
				iw = natural[0]
			}
			if ih == 0 {
				ih = natural[1]
			}
			ix := m.Content[0]
			if plain != "" {
				textLeft += iw + m.ItemSpace
			} else if align == 2 {
				ix += cw - iw
			} else if align == 4 {
				ix += cw/2 - iw/2
			}
			iconRect = gfc.Rect{X: int32(ix), Y: int32(m.Content[1] + ch/2 - ih/2), Width: int32(iw), Height: int32(ih)}
		}
		if plain != "" && textLeft < textRight {
			role := theme.TableTextDefault
			if !v.SelectionDisabled && (!t.Simple || selection.Column == pos.Column) {
				if selection.Active && selection.Row == pos.Row {
					role = theme.TableTextSelect
				} else if _, ok := selection.Ranges[pos.Row]; ok {
					role = theme.TableTextMultiselect
				}
			}
			font, err := fontForState(role != theme.TableTextDefault)
			if err != nil {
				s.err = fmt.Errorf("table %s cell font: %w", v.Name, err)
				return view
			}
			rect := gfc.Rect{X: int32(textLeft), Y: int32(min(height, m.Content[1]+m.Text[1])), Width: int32(textRight - textLeft), Height: int32(max(0, ch-m.Text[1]-m.Text[3]))}
			s.drawTableCaption(box, tableCaptionKey{source.screen.screen.Handle(), source.screen.screen.Activation(), v.Name, pos},
				tableCaptionStyle{text: cellCaption(cell), rect: rect, align: align, style: v.NamedStyle, font: font,
					defaultFont: s.w.font.info.Face, smallTag: s.w.font.game.smallTag, largeTag: s.w.font.game.largeTag, generation: s.w.textures.generation}, inks.get(s, v, view.activityRef(), role))
		}
		if icon != nil {
			s.place(icon, iconRect)
			s.set(box, "move_child", icon, -1)
		}
	}
	view.observe(s)
	return view
}
