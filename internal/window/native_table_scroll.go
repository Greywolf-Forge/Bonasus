//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"math"
	"runtime/cgo"
	"slices"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type nativeTableScroll struct {
	table                      *nativeTable
	barID                      uint64
	metrics                    theme.TableScrollMetrics
	children                   [][2]uint64
	middle                     *scrollMiddleVisual
	arrows                     [2]*staticEditArrow
	geometry                   gfc.ScrollGeometry
	rangeState                 gfc.ScrollRange
	ready, refreshing, visible bool
	rangeSync, input, painting bool
	inputNodes                 map[uint64]cgo.Handle
	shaftState                 [3]string
	gripState                  string
	arrowState                 [2]string
	inside                     bool
	hoverSide                  int
}

func (b *nativeTableScroll) check() error {
	d := b.table
	if _, err := d.current(); err != nil {
		return err
	}
	if d.scrollPresentation != b {
		return errors.New("native Table Scroll binding changed")
	}
	s := scene{w: d.window}
	bar, err := s.tableNode(b.barID, d.view.scrollID)
	if err != nil {
		return err
	}
	actual := s.borrowedNode(s.objectByID(d.view.scrollID), "get_v_scroll_bar")
	if actual == nil || actual != bar {
		return errors.Join(s.err, errors.New("native Table borrowed VScroll changed"))
	}
	return s.checkEdges(b.children)
}
func (b *nativeTableScroll) retain(id, parentID uint64) {
	if b.table.released {
		return
	}
	b.table.keepNode(id)
	for i := range b.children {
		if b.children[i][0] == id {
			b.children[i][1] = parentID
			return
		}
	}
	b.children = append(b.children, [2]uint64{id, parentID})
}
func (b *nativeTableScroll) scene() scene {
	return scene{w: b.table.window, nativeGuard: b.check, retainChild: b.retain}
}

func (b *nativeTableScroll) retireGrip(s *scene, node nodeRef) error {
	if !s.checkNativeGuard() {
		return s.err
	}
	id := uint64(s.integer(node, "get_instance_id"))
	if s.err != nil || id == 0 {
		return errors.Join(s.err, errors.New("native Scroll Grip identity unavailable"))
	}
	removed := map[uint64]bool{id: true}
	for {
		changed := false
		for _, edge := range b.children {
			if removed[edge[1]] && !removed[edge[0]] {
				removed[edge[0]], changed = true, true
			}
		}
		if !changed {
			break
		}
	}
	if !slices.ContainsFunc(b.children, func(edge [2]uint64) bool { return edge[0] == id }) {
		return errors.New("native Scroll Grip was not owned")
	}
	if p := b.table.window.staticScrollPress; p != nil && p.table == b && p.drag != nil {
		b.table.window.staticScrollPress = nil
	}
	b.children = slices.DeleteFunc(b.children, func(edge [2]uint64) bool { return removed[edge[0]] })

	s.w.destroySceneNode(node)
	s.err = errors.Join(s.err, s.w.guiFailure, s.w.drawFailure)
	read := scene{w: s.w}
	for id := range removed {
		if read.objectByID(id) != nil {
			s.err = errors.Join(s.err, fmt.Errorf("native Scroll Grip child %d survived removal", id))
		}
	}
	s.err = errors.Join(s.err, read.err)
	s.checkNativeGuard()
	if s.err == nil {
		b.forgetInputNodes(removed)
		b.table.ownedNodes = slices.DeleteFunc(b.table.ownedNodes, func(id uint64) bool { return removed[id] })
	}
	return s.err
}

func (b *nativeTableScroll) layout(length int32) (gfc.ScrollGeometry, error) {
	v := b.table.view
	pitch, client, count := int64(v.geometry.rowHeight), int64(v.geometry.pageHeight), int64(v.widget.Table.Rows)
	if pitch < 0 || count < 0 || count > 0 && (pitch == 0 || client < pitch) {
		return gfc.ScrollGeometry{}, errors.New("native Table Scroll requires positive whole-row layout")
	}
	total := count * pitch
	if total > math.MaxInt32 {
		return gfc.ScrollGeometry{}, errors.New("native Table raw Scroll extent exceeds coordinates")
	}
	maximum := int64(0)
	if pitch > 0 {
		maximum = max(int64(0), count-max(int64(1), client/pitch)) * pitch
	}
	a, z := b.metrics.BarArrows[1][0].Preferred[1], b.metrics.BarArrows[1][1].Preferred[1]
	if a <= 0 || z <= 0 || int64(a)+int64(z) >= int64(length) {
		return gfc.ScrollGeometry{}, errors.New("native Table Scroll needs nonoverlapping arrow ends")
	}
	m := b.metrics.BarMiddle[1]
	return gfc.ScrollRangeGeometry(int32(maximum), int32(total)-1, length, a, z, m.Minimum, m.Inset)
}

func (b *nativeTableScroll) refresh(_ *scene) error {
	if v := b.table.view; v != nil && v.scrollState != nil {
		return v.scrollState.effects(func(s *scene) error {
			s.retainChild = b.retain
			return b.refreshScene(s)
		})
	}
	s := b.scene()
	return b.refreshScene(&s)
}

func (b *nativeTableScroll) refreshScene(s *scene) (err error) {
	if b.refreshing {
		return nil
	}
	b.refreshing = true
	defer func() { b.refreshing = false }()
	if !s.checkNativeGuard() {
		return s.err
	}
	v := b.table.view
	if v.dirty || v.refreshing {

		b.ready = false
		return nil
	}
	bar := s.objectByID(b.barID)
	b.visible = s.integer(bar, "is_visible_in_tree") != 0
	if !b.visible {
		b.ready = true
		return s.err
	}
	rect := s.observedRect(bar)
	if rect[2] <= 0 || rect[3] <= 0 {
		b.ready = false
		return s.err
	}
	cross, length := int32(rect[2]), int32(rect[3])
	if float32(cross) != rect[2] || float32(length) != rect[3] || cross != b.metrics.Scroll[0] {
		return errors.Join(s.err, fmt.Errorf("native Table Scroll allocation differs from source dimensions: rect=%v want_cross=%d", rect, b.metrics.Scroll[0]))
	}
	g, err := b.layout(length)
	if err != nil {
		return err
	}

	maximum, page := s.real(bar, "get_max"), s.real(bar, "get_page")
	if s.err != nil {
		return s.err
	}
	if math.IsNaN(maximum) || math.IsNaN(page) || math.IsInf(maximum, 0) || math.IsInf(page, 0) ||
		maximum < 0 || page < 0 || maximum > math.MaxInt32 || page > math.MaxInt32 {
		return errors.New("native Table Range outside signed source geometry")
	}
	effective := max(float64(0), maximum-page)
	if effective != float64(g.Maximum) {
		return fmt.Errorf("native Table range %g differs from source maximum %d", effective, g.Maximum)
	}
	value := int32(s.integer(s.objectByID(v.scrollID), "get_v_scroll"))
	r := b.rangeState
	if b.geometry.Track == 0 || b.geometry != g {
		r, err = gfc.NewScrollRange(g.Maximum, g.Travel, value)
	} else if v.scrollState == nil || b.rangeSync {
		err = r.SetValue(value)
	}
	if err != nil {
		return err
	}
	active, err := s.buttonWindowActive(bar)
	if err != nil {
		return err
	}
	state := "Default"
	disabled := v.widget.Disabled || g.Maximum == 0
	if disabled {
		state = "Disable"
	}
	if !active {
		state = "Winoff"
		if disabled {
			state = "WinoffDisable"
		}
	}
	names, grip, arrowNames := b.refreshStates(state, disabled, active)
	if err = b.middle.place(s, 1, cross, g, r, names, grip); err != nil {
		return err
	}
	if err = b.bindGripInput(s); err != nil {
		return err
	}
	for end, arrow := range b.arrows {
		start := int32(0)
		height := b.metrics.BarArrows[1][end].Preferred[1]
		if end == 1 {
			start = length - height
		}
		s.place(arrow.node, gfc.Rect{Y: start, Width: cross, Height: height})
		arrow.skin.show(s, arrowNames[end])
	}
	s.checkNativeGuard()
	if s.err != nil {
		return s.err
	}
	b.geometry, b.rangeState, b.ready, b.rangeSync = g, r, true, false
	return nil
}

func (d *nativeTable) BindScrollPresentation() (err error) {
	if _, err = d.current(); err != nil {
		return err
	}
	if d.scrollPresentation != nil {
		return errors.New("native Table Scroll is already bound")
	}
	metrics, err := d.view.widget.NamedStyle.TableScrollMetrics()
	if err != nil {
		return err
	}
	if metrics.Scroll[0] <= 0 {
		return errors.New("native Table Scroll needs positive source width")
	}
	if err = metrics.ValidatePaintLayers(1); err != nil {
		return err
	}
	read := scene{w: d.window}
	scroll := read.objectByID(d.view.scrollID)
	bar := read.borrowedNode(scroll, "get_v_scroll_bar")
	if bar == nil {
		return errors.Join(read.err, errors.New("native Table has no borrowed VScroll"))
	}
	b := &nativeTableScroll{table: d, barID: uint64(read.integer(bar, "get_instance_id")), metrics: metrics}
	initial, err := b.layout(int32(d.view.geometry.pageHeight))
	if err != nil {
		return err
	}
	if read.err != nil {
		return read.err
	}
	d.scrollPresentation = b
	defer func() {
		if err != nil {
			d.fail(err)
			err = errors.Join(d.err, d.Close())
		}
	}()
	s := b.scene()
	if !s.checkNativeGuard() {
		return s.err
	}

	s.set(scroll, "set_mouse_filter", 2)

	s.set(bar, "set_self_modulate", rgba{1, 1, 1, 0})
	s.set(bar, "set_mouse_filter", 2)
	s.set(bar, "set_focus_mode", 0)
	s.projectScrollBarCross(bar, 1, metrics.Scroll[0])
	if s.err != nil {
		return s.err
	}
	s.set(bar, "set_custom_minimum_size", vec2{float32(metrics.Scroll[0]), 0})
	b.middle, err = s.newScrollMiddle(bar, 1, metrics.Scroll[0], metrics.BarMiddle[1], initial, 2)
	if err != nil {
		return err
	}
	b.middle.retireGrip = b.retireGrip

	for end := range b.arrows {
		height := metrics.BarArrows[1][end].Preferred[1]
		arrow := &staticEditArrow{node: s.add(bar, "Control")}
		b.arrows[end] = arrow
		s.set(arrow.node, "set_mouse_filter", 2)
		s.set(arrow.node, "set_focus_mode", 0)
		arrow.skin = s.staticArrowSkin(arrow.node, gfc.Rect{Width: metrics.Scroll[0], Height: height}, metrics.BarArrows[1][end].Style, &d.report)
		if s.err != nil {
			return s.err
		}
	}

	d.view.dirty = true
	d.refreshers = append(d.refreshers, b.refresh)
	s.checkNativeGuard()
	return s.err
}
