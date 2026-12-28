//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"maps"
	"runtime/cgo"
	"slices"

	"bonasusx5/internal/gfc"
)

type nativeTable struct {
	window                      *Window
	parentID, rootID            uint64
	view                        *tableView
	model                       *gfc.Table
	inners                      []*tableInnerVisual
	bindings                    []cgo.Handle
	ownedNodes                  []uint64
	closing                     bool
	closePending                bool
	closeQueued                 bool
	messageHolds                int
	afterRelease                []func()
	refreshers                  []func(*scene) error
	toggleBindings              map[gfc.TablePosition]*nativeToggleBinding
	scrollPresentation          *nativeTableScroll
	childFocus                  *nativeTableFocus
	report                      SceneReport
	attached, retired, released bool
	err                         error
}

func (d *nativeTable) owner() tableOwner {
	return tableOwner{
		current:    func() bool { _, err := d.current(); return err == nil },
		fail:       d.fail,
		keepSignal: func(h cgo.Handle) { d.bindings = append(d.bindings, h) },
		keepNode:   d.keepNode,
		forgetNodes: func(ids []uint64) {
			d.ownedNodes = slices.DeleteFunc(d.ownedNodes, func(id uint64) bool { return slices.Contains(ids, id) })
		},
		keepInner: func(inner *tableInnerVisual) { d.inners = append(d.inners, inner) },
		keepView:  func(view *tableView) { d.view = view },
	}
}
func (s *scene) newNativeTable(parent nodeRef, value gfc.ScreenWidget, query tableControlQuery) (*nativeTable, error) {
	if err := s.w.check(); err != nil {
		return nil, err
	}
	if err := errors.Join(s.err, s.w.guiFailure, s.w.drawFailure); err != nil {
		return nil, err
	}
	if parent == nil || value.Table == nil || value.Rect.Width <= 0 || value.Rect.Height <= 0 {
		return nil, errors.New("native Table needs a live parent, data and positive bounds")
	}
	parentID := uint64(s.integer(parent, "get_instance_id"))
	if _, err := s.nativeControlParent(parentID, "native Table"); err != nil {
		return nil, err
	}

	model := *value.Table
	model.Cells = maps.Clone(model.Cells)
	model.Column = maps.Clone(model.Column)
	model.Sizing.Weights = slices.Clone(model.Sizing.Weights)
	model.Selection.Ranges = maps.Clone(model.Selection.Ranges)
	model.Selection.EnsureRows = slices.Clone(model.Selection.EnsureRows)
	value.Table = &model
	seen := make(map[uint64]bool)
	for pos, cell := range model.Cells {
		if pos.Row < 0 || pos.Row >= model.Rows || pos.Column < 0 || pos.Column >= model.Columns || cell.Kind != gfc.TableControl || cell.Control == 0 || seen[cell.Control] || s.objectByID(cell.Control) == nil {
			return nil, errors.Join(s.err, errors.New("native Table requires distinct actual physical child references"))
		}
		seen[cell.Control] = true
	}
	d := &nativeTable{window: s.w, parentID: parentID, model: &model}
	build := scene{w: s.w}
	holder := build.make("Control")
	source := tableSource{owner: d.owner(), query: query, scroll: func(*scene, nodeRef, gfc.ScreenWidget, tableGeometry) scrollPosition { return scrollPosition{} }}
	view := build.buildTable(holder, value, &d.report, source)
	d.view = view
	if view != nil {
		d.rootID = uint64(build.integer(view.root, "get_instance_id"))
		build.place(view.root, value.Rect)
	}
	cleanup := func() error {
		s.w.destroySceneNode(holder)
		return d.Close()
	}
	if build.err != nil || view == nil {
		return nil, errors.Join(build.err, cleanup())
	}

	parent, err := build.nativeControlParent(parentID, "native Table")
	if err != nil {
		return nil, errors.Join(err, cleanup())
	}
	build.noticeRetained(view.root, "tree_exiting", func() { d.retired = true; d.attached = false; d.dropScrollCapture() }, d.owner().keepSignal)
	if build.err != nil {
		return nil, errors.Join(build.err, cleanup())
	}
	build.set(holder, "remove_child", view.root)
	if build.err != nil {
		return nil, errors.Join(build.err, cleanup())
	}
	d.attached = true
	view.parentID = parentID
	build.set(parent, "add_child", view.root)
	if build.err == nil {
		_, build.err = d.current()
	}
	if build.err != nil {
		d.fail(build.err)
		return nil, errors.Join(d.err, cleanup())
	}
	s.w.destroySceneNode(holder)
	s.w.nativeTables = append(s.w.nativeTables, d)
	return d, nil
}

func (d *nativeTable) current() (nodeRef, error) {
	if d == nil || d.released || d.retired || !d.attached || d.view == nil {
		return nil, errors.New("retired native Table")
	}
	if err := d.window.check(); err != nil {
		return nil, err
	}
	if err := errors.Join(d.err, d.window.guiFailure, d.window.drawFailure); err != nil {
		return nil, err
	}
	s := scene{w: d.window}
	root := s.objectByID(d.rootID)
	if root == nil {
		return nil, errors.Join(s.err, errors.New("native Table root no longer exists"))
	}
	parent := s.nodeParent(root)
	if parent == nil || uint64(s.integer(parent, "get_instance_id")) != d.parentID {
		return nil, errors.Join(s.err, errors.New("native Table parent changed"))
	}
	edges := [...][2]uint64{{d.view.scrollID, d.rootID}, {d.view.contentID, d.view.scrollID}}
	if err := s.checkEdges(edges[:]); err != nil {
		return nil, err
	}
	return root, nil
}

func (d *nativeTable) Bind(pos gfc.TablePosition) (err error) {
	if _, err = d.current(); err != nil {
		return err
	}
	view := d.view
	slot, ok := view.slots[pos]
	if !ok {
		return errors.New("native Table has no requested control slot")
	}
	s := scene{w: d.window}
	id := view.widget.Table.Cells[pos].Control
	node := s.objectByID(id)
	parent, err := view.node(&s, slot.id, view.contentID)
	if err != nil || node == nil {
		return errors.Join(err, s.err, errors.New("native Table bind references a retired node"))
	}
	old := s.nodeParent(node)
	if old != nil && old != parent {
		return errors.Join(s.err, errors.New("native Table child already has another parent"))
	}
	if s.err != nil {
		return s.err
	}
	reached := false
	defer func() {
		if err != nil && reached {
			d.fail(err)
			err = errors.Join(d.err, d.Close())
		}
	}()

	d.keepNode(id)
	reached = true
	if old == nil {
		s.set(parent, "add_child", node)
	}
	if _, err = view.node(&s, id, slot.id); err != nil {
		return err
	}
	if err = view.place(&s, id, slot.id, slot.rect); err != nil {
		return err
	}
	node, err = view.node(&s, id, slot.id)
	if err != nil {
		return err
	}
	return view.bind(&s, pos, node)
}

func (d *nativeTable) ShowRows(count int) error {
	if _, err := d.current(); err != nil {
		return err
	}
	v := d.view
	if count < 1 || count > int(d.model.Rows) || v.refreshing {
		return errors.New("invalid native Table row extent")
	}
	if count == int(v.widget.Table.Rows) {
		return nil
	}
	next := d.model
	if count < int(next.Rows) {
		subset := *next
		subset.Rows = int32(count)
		subset.Cells = make(map[gfc.TablePosition]gfc.TableCell)
		for pos, cell := range next.Cells {
			if pos.Row < subset.Rows {
				subset.Cells[pos] = cell
			}
		}
		next = &subset
	}
	v.widget.Table = next
	v.dirty = true
	return nil
}

func (d *nativeTable) Resize(rect gfc.Rect) (err error) {
	if _, err = d.current(); err != nil {
		return err
	}
	if rect.Width <= 0 || rect.Height <= 0 {
		return errors.New("native Table needs positive bounds")
	}
	view := d.view
	if rect == view.widget.Rect {
		return nil
	}
	viewport := tableViewport(view.widget, view.metrics, int(rect.Width), int(rect.Height))
	if _, err = resolveTableGeometry(view.widget, view.metrics, view.columns, viewport, int(viewport.Width)); err != nil {
		return err
	}
	s := scene{w: d.window}
	if err = view.place(&s, d.rootID, d.parentID, rect); err != nil {
		d.fail(err)
		return errors.Join(d.err, d.Close())
	}
	view.widget.Rect = rect
	view.dirty = true
	for _, inner := range d.inners {
		inner.dirty = true
	}
	return nil
}

func (d *nativeTable) keepNode(id uint64) {
	if id != 0 && !slices.Contains(d.ownedNodes, id) {
		d.ownedNodes = append(d.ownedNodes, id)
	}
}

func (d *nativeTable) fail(err error) {
	if err == nil {
		return
	}
	if d.err == nil {
		d.err = fmt.Errorf("native Table stopped after native effects: %w", err)
	}
	if d.window.guiFailure == nil {
		d.window.guiFailure = d.err
	}
}
func (d *nativeTable) Close() (err error) {
	if d == nil || d.released || d.closing {
		return nil
	}
	if err = d.window.check(); err != nil {
		return err
	}
	deferred := d.window.nativeCallDepth != 0 || d.messageHolds != 0
	drain := d.window.withNativeCall(func() {
		wasAttached := !d.retired && d.attached
		d.retired, d.attached, d.closePending = true, false, true
		d.dropScrollCapture()
		d.fail(d.window.retireNativeMessageOwner(d))
		d.queueCloseIfReady()

		if wasAttached && deferred {
			s := scene{w: d.window}
			if root := s.objectByID(d.rootID); root != nil {
				s.set(root, "hide")
			}
			d.fail(s.err)
		}
		err = d.err
	})
	return errors.Join(err, drain)
}

func (d *nativeTable) queueCloseIfReady() {
	if d.closePending && !d.closeQueued && !d.closing && !d.released && d.messageHolds == 0 {
		d.closeQueued = true
		d.window.nativeRetirements = append(d.window.nativeRetirements, d)
	}
}

func (d *nativeTable) finishClose() error {
	d.closing = true
	defer func() { d.closing = false }()

	if v := d.view; v != nil {
		d.keepNode(v.scrollID)
		d.keepNode(v.contentID)
		d.keepNode(v.decorID)
		for _, slot := range v.slots {
			d.keepNode(slot.id)
		}
	}
	var cleanupErr, retirementErr error
	destroy := func(id uint64) {
		if id == 0 {
			return
		}
		s := scene{w: d.window}
		if node := s.objectByID(id); node != nil {
			retirementErr = errors.Join(retirementErr, d.window.destroySceneNode(node))
		}
		cleanupErr = errors.Join(cleanupErr, s.err)
	}
	for i := len(d.ownedNodes) - 1; i >= 0; i-- {
		if id := d.ownedNodes[i]; id != d.rootID {
			destroy(id)
		}
	}
	destroy(d.rootID)
	if cleanupErr != nil {
		return errors.Join(d.err, cleanupErr, retirementErr)
	}

	for _, h := range d.bindings {
		h.Delete()
	}
	d.bindings, d.refreshers, d.inners, d.ownedNodes = nil, nil, nil, nil
	d.view = nil
	d.toggleBindings = nil
	d.released, d.closePending = true, false
	d.window.nativeTables = slices.DeleteFunc(d.window.nativeTables, func(v *nativeTable) bool { return v == d })

	after := d.afterRelease
	d.afterRelease = nil
	for _, ready := range after {
		ready()
	}
	if retirementErr == nil {
		return d.err
	}
	return errors.Join(d.err, retirementErr)
}
func (w *Window) closeNativeTables() error {
	var err error
	tables := append([]*nativeTable(nil), w.nativeTables...)
	for i := len(tables) - 1; i >= 0; i-- {
		err = errors.Join(err, tables[i].Close())
	}
	return err
}

func (w *Window) advanceNativeTables() error {
	for _, d := range append([]*nativeTable(nil), w.nativeTables...) {
		if d.retired {
			if err := d.Close(); err != nil {
				return err
			}
			continue
		}
		if _, err := d.current(); err != nil {
			d.fail(err)
			return w.stopNativeControls(d.err)
		}
		s := scene{w: w}
		err := d.view.refresh(&s)
		if err == nil {
			for _, inner := range d.inners {
				if err = inner.refresh(&s); err != nil {
					break
				}
			}
		}
		if err == nil {
			for _, refresh := range d.refreshers {
				if !d.owner().current() {
					break
				}
				if err = refresh(&s); err != nil {
					break
				}
			}
		}
		if err = errors.Join(err, s.err); err != nil {
			d.fail(err)
			return w.stopNativeControls(d.err)
		}
	}
	return nil
}

type nativeRetirement interface {
	finishNativeRetirement() error
}

func (d *nativeTable) finishNativeRetirement() error {
	d.closeQueued = false
	if d.closePending && !d.released && !d.closing && d.messageHolds == 0 {
		return d.finishClose()
	}

	return nil
}

func (w *Window) withNativeCall(use func()) (err error) {
	w.nativeCallDepth++
	defer func() {
		w.nativeCallDepth--
		if w.nativeCallDepth == 0 && !w.nativeDraining && len(w.nativeRetirements) != 0 {
			err = errors.Join(err, w.finishNativeRetirements())
		}
	}()
	use()
	return nil
}
func (w *Window) finishNativeRetirements() (err error) {
	w.nativeDraining = true
	defer func() { w.nativeDraining = false }()
	for len(w.nativeRetirements) != 0 {
		retired := w.nativeRetirements
		w.nativeRetirements = nil
		for _, d := range retired {
			err = errors.Join(err, d.finishNativeRetirement())
		}
	}
	return err
}

func (w *Window) hasLiveNativeTable() bool {
	for _, table := range w.nativeTables {
		if !table.retired && !table.released {
			return true
		}
	}
	return false
}
