//go:build libgodot && linux && amd64 && cgo

package window

// #include "scene.h"
import "C"

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type tableGeometry struct {
	rows                                                   gfc.TableRowLayout
	viewport                                               gfc.Rect
	available, rowHeight, pageHeight, contentHeight, width int
	widths                                                 map[int32]int32
	origin                                                 map[int32]int
}

func tableViewport(v gfc.ScreenWidget, m theme.TableMetrics, width, height int) gfc.Rect {
	return gfc.TableViewport(m, v.Table.Header, width, height)
}

func resolveTableGeometry(v gfc.ScreenWidget, m theme.TableMetrics, columns tableColumnLayout, viewport gfc.Rect, available int) (tableGeometry, error) {
	t := v.Table
	g := tableGeometry{viewport: viewport, available: available, rowHeight: m.RowHeight,
		pageHeight: int(viewport.Height), widths: columns.widths, origin: make(map[int32]int)}
	if available < 0 || available > math.MaxInt32 || m.RowHeight < 0 || t.Rows < 0 || t.Columns < 0 {
		return tableGeometry{}, errors.New("Table geometry outside ordinary signed coordinates")
	}
	if m.RowHeight == 0 && t.Rows != 0 {
		return tableGeometry{}, errors.New("native Table zero row pitch is outside the scrolling profile")
	}
	if t.Sizing.ColumnMode == gfc.TableColumnsWeighted {
		if t.Rows > 0 && g.pageHeight < m.RowHeight {
			return tableGeometry{}, errors.New("weighted native Table sub-row viewport is not bound")
		}
		widths, err := t.WeightedColumnWidths(int32(available))
		if err != nil {
			return tableGeometry{}, err
		}
		g.widths = make(map[int32]int32, len(widths))
		for col, width := range widths {
			g.widths[int32(col)] = width
		}
	}
	rows, err := t.RowLayout(m.RowHeight)
	if err != nil {
		return tableGeometry{}, fmt.Errorf("table %s: %w", v.Name, err)
	}
	g.rows = rows
	if g.contentHeight, err = rows.ScrollExtent(g.pageHeight); err != nil {
		return tableGeometry{}, fmt.Errorf("table %s: %w", v.Name, err)
	}
	for _, col := range slices.Sorted(maps.Keys(g.widths)) {
		if columns.unknown[col] {
			break
		}
		width := g.widths[col]
		if width < 0 || int(width) > math.MaxInt32-g.width {
			return tableGeometry{}, fmt.Errorf("table %s exceeds native column coordinates", v.Name)
		}
		g.origin[col] = g.width
		g.width += int(width)
	}
	return g, nil
}

func (v *tableView) prepareDecoration(s *scene, g tableGeometry, offset int, edges *[][2]uint64) (nodeRef, tablePaintRefresh, tablePaintRefresh, SceneReport, error) {
	outer := s
	local := *s
	s = &local
	defer func() { outer.err = errors.Join(outer.err, s.err) }()
	originalGuard := s.nativeGuard
	s.nativeGuard = func() error {
		if originalGuard != nil {
			if err := originalGuard(); err != nil {
				return err
			}
		}
		read := scene{w: s.w}
		return read.checkTablePaint(*edges)
	}
	s.retainChild = func(id, parent uint64) {
		if v.source.owner.keepNode != nil {
			v.source.owner.keepNode(id)
		}
		for i := range *edges {
			if (*edges)[i][0] == id {
				(*edges)[i][1] = parent
				return
			}
		}
		*edges = append(*edges, [2]uint64{id, parent})
	}
	var report SceneReport
	holder := s.make("Control")
	if s.err != nil {
		return nil, nil, nil, report, s.err
	}
	holderID := uint64(s.integer(holder, "get_instance_id"))
	s.retainChild(holderID, 0)
	s.set(holder, "set_mouse_filter", 2)
	s.place(holder, gfc.Rect{Width: int32(g.width), Height: int32(g.contentHeight)})
	if len(v.columns.unknown) != 0 {
		report.PendingGraphics = append(report.PendingGraphics, v.widget.Name+": row skin extent depends on unresolved intrinsic column")
		oldEdges := *edges
		*edges = nil
		s.w.destroySceneNode(holder)
		if err := s.retireTablePaint(v.source.owner, oldEdges); err != nil {
			return nil, nil, nil, report, err
		}
		return nil, nil, nil, report, s.err
	}
	vg, hg := v.widget.Table.Grid(v.metrics.VGrid, v.metrics.HGrid)
	grid, err := s.drawTableGrid(holder, v.widget, v.activity, vg, hg, g.widths, g.origin, g, offset, v.paintPosition, &report)
	if err != nil {
		return holder, nil, nil, report, err
	}
	rows, err := s.drawTableRows(holder, v.widget, v.activity, g, offset, v.paintPosition, &report)
	if err == nil && s.err == nil && s.integer(holder, "get_child_count") == 0 {

		oldEdges := *edges
		*edges = nil
		s.w.destroySceneNode(holder)
		if err = s.retireTablePaint(v.source.owner, oldEdges); err != nil {
			return nil, nil, nil, report, err
		}
		holder = nil
	}
	return holder, grid, rows, report, errors.Join(err, s.err)
}

func (v *tableView) observe(s *scene) {
	v.dirty = true
	v.source.owner.keepView(v)
	dirty := func(*scene) error { v.dirty = true; return nil }
	v.source.owner.observe(s, v.root, "resized", dirty)
	v.source.owner.observe(s, v.scroll, "resized", dirty)
	v.source.owner.observe(s, v.content, "resized", dirty)

	v.source.owner.observe(s, v.scroll, "sort_children", func(view *scene) error {
		v.dirty = true
		return v.reflow(view, true)
	})
	bar := s.borrowedNode(v.scroll, "get_v_scroll_bar")
	v.source.owner.observe(s, bar, "value_changed", func(view *scene) error {
		offset := view.integer(v.scroll, "get_v_scroll")
		if v.scrollState != nil {
			return v.scrollState.nativeValue(view, offset)
		}
		if v.gridRefresh != nil {
			v.gridRefresh(view, offset)
		}
		if v.rowRefresh != nil {
			v.rowRefresh(view, offset)
		}
		return view.err
	})
}

func (s *scene) tableNode(id, parentID uint64) (nodeRef, error) {
	if s.err != nil {
		return nil, s.err
	}
	node := s.objectByID(id)
	if node == nil {
		return nil, errors.Join(s.err, fmt.Errorf("Table native node %d retired", id))
	}
	if parentID != 0 {
		parent := s.nodeParent(node)
		if parent == nil || uint64(s.integer(parent, "get_instance_id")) != parentID {
			return nil, errors.Join(s.err, fmt.Errorf("Table native node %d changed parent", id))
		}
	}
	return node, s.err
}

func (s *scene) checkEdges(edges [][2]uint64) error {
	if s.err != nil || len(edges) == 0 {
		return s.err
	}
	var failed C.int64_t
	var failure C.x5_win_error
	first := (*C.uint64_t)(unsafe.Pointer(unsafe.SliceData(edges)))
	if C.x5_scene_check_edges(s.w.native, first, C.size_t(len(edges)), &failed, &failure) == 0 {
		s.err = errors.New(C.GoString(&failure.text[0]))
		return s.err
	}
	if failed < 0 {
		return nil
	}
	edge := edges[failed]
	if _, err := s.tableNode(edge[0], edge[1]); err != nil {
		return err
	}
	return fmt.Errorf("Table native node %d changed during its check", edge[0])
}
func (v *tableView) hierarchy(s *scene) error {
	if !s.checkNativeGuard() {
		return s.err
	}
	if !v.source.owner.current() {
		return errors.New("Table owner retired during native effects")
	}
	edges := [...][2]uint64{{v.rootID, v.parentID}, {v.scrollID, v.rootID}, {v.contentID, v.scrollID}}
	return s.checkEdges(edges[:])
}
func (v *tableView) node(s *scene, id, parentID uint64) (nodeRef, error) {
	if err := v.hierarchy(s); err != nil {
		return nil, err
	}
	return s.tableNode(id, parentID)
}
func (v *tableView) set(s *scene, id, parentID uint64, method string, args ...any) error {
	node, err := v.node(s, id, parentID)
	if err != nil {
		return err
	}
	s.set(node, method, args...)
	_, err = v.node(s, id, parentID)
	return errors.Join(s.err, err)
}
func (v *tableView) place(s *scene, id, parentID uint64, r gfc.Rect) error {
	if err := v.set(s, id, parentID, "set_position", vec2{float32(r.X), float32(r.Y)}); err != nil {
		return err
	}
	return v.set(s, id, parentID, "set_size", vec2{float32(r.Width), float32(r.Height)})
}
func (v *tableView) retained(s *scene) error {
	if err := v.hierarchy(s); err != nil {
		return err
	}
	return s.checkEdges(v.slotEdges())
}

func (v *tableView) slotEdges() [][2]uint64 {
	edges := v.edges[:0]
	for pos, slot := range v.slots {
		edges = append(edges, [2]uint64{slot.id, v.contentID})
		if id := v.children[pos]; id != 0 {
			edges = append(edges, [2]uint64{id, slot.id})
		}
	}
	v.edges = edges
	return edges
}

func (v *tableView) bind(s *scene, pos gfc.TablePosition, child nodeRef) error {
	slot, ok := v.slots[pos]
	if !ok || child == nil || s.nodeParent(child) != slot.node {
		return errors.Join(s.err, errors.New("Table child is not mounted in its actual slot"))
	}
	id := uint64(s.integer(child, "get_instance_id"))
	if id == 0 || s.err != nil {
		return errors.Join(s.err, errors.New("Table child has no native identity"))
	}
	v.children[pos] = id
	return nil
}

func (v *tableView) refresh(s *scene) error {
	return v.reflow(s, false)
}

func (v *tableView) reflow(s *scene, sorting bool) error {
	if st := v.scrollState; st != nil {
		return st.effects(func(view *scene) error { return v.refreshGeometry(view, sorting) })
	}
	return v.refreshGeometry(s, sorting)
}

func (v *tableView) refreshGeometry(s *scene, sorting bool) (err error) {
	if !v.dirty || v.refreshing || !v.source.owner.current() {
		return nil
	}
	if err = v.hierarchy(s); err != nil {
		return err
	}
	if s.integer(v.root, "is_visible_in_tree") == 0 {
		return s.err
	}
	v.refreshing = true
	defer func() { v.refreshing = false }()
	root, scroll, content := s.observedRect(v.root), s.observedRect(v.scroll), s.observedRect(v.content)
	if s.err != nil {
		return s.err
	}
	rootSize := vec2{root[2], root[3]}
	rootChanged := rootSize != v.rootSize
	viewport := gfc.Rect{X: int32(scroll[0] - root[0]), Y: int32(scroll[1] - root[1]), Width: int32(max(float32(0), scroll[2])), Height: int32(max(float32(0), scroll[3]))}
	if rootChanged {
		viewport = tableViewport(v.widget, v.metrics, int(root[2]), int(root[3]))
	}
	available := max(0, min(int(viewport.Width), int(content[2])))
	candidate, err := resolveTableGeometry(v.widget, v.metrics, v.columns, viewport, available)
	if err != nil {
		return err
	}

	rowExtentChanged := candidate.rows.Pixels() != v.geometry.rows.Pixels()
	if rootChanged || rowExtentChanged && candidate.contentHeight != v.contentHeight {

		if sorting {
			return nil
		}
		if rootChanged {
			if err = v.place(s, v.scrollID, v.rootID, viewport); err != nil {
				return err
			}
		}
		if err = v.set(s, v.contentID, v.scrollID, "set_custom_minimum_size", vec2{0, float32(candidate.contentHeight)}); err != nil {
			return err
		}
		v.rootSize, v.contentHeight = rootSize, candidate.contentHeight
		v.dirty = true
		return nil
	}
	candidate.contentHeight = v.contentHeight
	if err = v.retained(s); err != nil {
		return err
	}
	old := v.geometry
	sameGeometry := !rowExtentChanged && candidate.viewport == old.viewport && candidate.available == old.available && candidate.rowHeight == old.rowHeight && candidate.contentHeight == old.contentHeight
	if sameGeometry && v.activity == v.paintedActivity {
		v.dirty = false
		if st := v.scrollState; st != nil && st.pending {
			return st.apply(st.position)
		}
		return nil
	}
	offset := s.integer(v.scroll, "get_v_scroll")
	if v.scrollState != nil {
		if !sameGeometry {
			if err = v.scrollState.resize(candidate); err != nil {
				return err
			}
		}
		offset = int(v.scrollState.position.Offset)
	}
	var edges [][2]uint64
	decor, grid, rows, report, err := v.prepareDecoration(s, candidate, offset, &edges)
	if err != nil {
		cleanup := scene{w: s.w}
		if len(edges) > 0 {
			if n := cleanup.objectByID(edges[0][0]); n != nil {
				s.w.destroySceneNode(n)
			}
		}
		return errors.Join(err, cleanup.err)
	}
	var decorID uint64
	if decor != nil {
		decorID = uint64(s.integer(decor, "get_instance_id"))
	}
	defer func() {
		if err == nil || decorID == 0 {
			return
		}
		cleanup := scene{w: s.w}
		if node := cleanup.objectByID(decorID); node != nil {
			s.w.destroySceneNode(node)
		}
		err = errors.Join(err, cleanup.err)
	}()
	if s.err != nil {
		return s.err
	}
	if decorID != 0 {
		container, err := v.node(s, v.contentID, v.scrollID)
		if err != nil {
			return err
		}
		s.set(container, "add_child", decor)
		edges[0][1] = v.contentID
		if err = s.checkTablePaint(edges); err != nil {
			return err
		}
		decor, err = v.node(s, decorID, v.contentID)
		if err != nil {
			return err
		}
		container, err = v.node(s, v.contentID, v.scrollID)
		if err != nil {
			return err
		}
		s.set(container, "move_child", decor, 0)
		if _, err = v.node(s, decorID, v.contentID); err != nil {
			return err
		}
	}
	if !sameGeometry {
		vg, hg := v.widget.Table.Grid(v.metrics.VGrid, v.metrics.HGrid)
		for _, pos := range v.columns.cells {
			slot, ok := v.slots[pos]
			if !ok {
				continue
			}
			left, known := candidate.origin[pos.Column]
			width := candidate.widths[pos.Column]
			shown := pos.Row < v.widget.Table.Rows && known && left < candidate.available && width > 0
			if err = v.set(s, slot.id, v.contentID, "set_visible", shown); err != nil {
				return err
			}
			if pos.Row >= v.widget.Table.Rows {
				continue
			}
			top, height := candidate.rows.Row(int(pos.Row))
			rect := gfc.Rect{Width: width, Height: int32(height)}
			if vg {
				rect.Width = max(0, rect.Width-1)
			}
			if hg {
				rect.Height = max(0, rect.Height-1)
			}
			if err = v.place(s, slot.id, v.contentID, gfc.Rect{X: int32(left), Y: int32(top), Width: rect.Width, Height: rect.Height}); err != nil {
				return err
			}
			if id := v.children[pos]; id != 0 {
				if err = v.place(s, id, slot.id, rect); err != nil {
					return err
				}
			}
			slot.rect = rect
			v.slots[pos] = slot
		}
	}

	if err = v.retained(s); err != nil {
		return err
	}
	if decorID != 0 {
		if _, err = v.node(s, decorID, v.contentID); err != nil {
			return err
		}
	}
	var oldDecor nodeRef
	if v.decorID != 0 {
		oldDecor, err = v.node(s, v.decorID, v.contentID)
		if err != nil {
			return err
		}
	}

	oldEdges := v.decorEdges
	v.decor, v.decorID, v.gridRefresh, v.rowRefresh, v.decorReport = decor, decorID, grid, rows, report
	v.decorEdges = edges
	s.w.destroySceneNode(oldDecor)
	if err = s.retireTablePaint(v.source.owner, oldEdges); err != nil {
		return err
	}
	if err = v.retained(s); err != nil {
		return err
	}
	if decorID != 0 {
		if _, err = v.node(s, decorID, v.contentID); err != nil {
			return err
		}
	}
	v.geometry = candidate
	v.paintedActivity = v.activity
	v.dirty = false
	if !sameGeometry && v.scrollState != nil {
		return v.scrollState.apply(v.scrollState.position)
	}
	return s.err
}

func (v *tableView) paintPosition(offset int, layout tableGeometry) (first, origin int) {
	if v.scrollState != nil {
		p := v.scrollState.position
		return int(max(0, p.FirstRow)), int(p.RowOrigin)
	}
	y := max(0, min(offset, layout.contentHeight-layout.pageHeight))
	first = max(0, layout.rows.At(y))
	origin, _ = layout.rows.Row(first)
	return first, origin
}
