//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"runtime/cgo"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type tableOwner struct {
	retain      *tabMount
	current     func() bool
	fail        func(error)
	keepSignal  func(cgo.Handle)
	keepNode    func(uint64)
	forgetNodes func([]uint64)
	keepInner   func(*tableInnerVisual)
	keepView    func(*tableView)
}

func (s *scene) screenTableOwner() tableOwner {
	tree := s.tree
	return tableOwner{
		current: func() bool {
			return tree.current() && tree.inputError == nil
		},
		fail: func(err error) {
			if err != nil && tree.inputError == nil {
				tree.inputError = err
			}
		},
		keepSignal: func(h cgo.Handle) { tree.textSignals = append(tree.textSignals, h) },
		keepInner:  func(v *tableInnerVisual) { tree.tableInners = append(tree.tableInners, v) },
		keepView:   func(v *tableView) { tree.tableViews = append(tree.tableViews, v) },
	}
}

func (o tableOwner) observe(s *scene, node nodeRef, signal string, use func(*scene) error) {
	window, initial := s.w, s.tree
	if o.keepNode != nil {
		o.keepNode(uint64(s.integer(node, "get_instance_id")))
	}
	s.noticeRetained(node, signal, func() {
		if !o.current() {
			return
		}
		tree := initial
		if o.retain != nil {
			tree = o.retain.tree
		}
		view := scene{w: window, tree: tree}
		err := use(&view)
		if err == nil {
			err = view.err
		} else if view.err != nil && !errors.Is(err, view.err) {
			err = errors.Join(err, view.err)
		}
		o.fail(err)
	}, o.keepSignal)
}

type tableScreenSource struct {
	screen gfc.Screen
	widget int
	signal cgo.Handle
}
type tableSource struct {
	owner  tableOwner
	query  tableControlQuery
	screen *tableScreenSource
	scroll func(*scene, nodeRef, gfc.ScreenWidget, tableGeometry) scrollPosition
}
type tablePaintRefresh func(*scene, int)

func (v *tableView) activityRef() gfc.ActivityRef {
	if v.source.screen == nil {
		return gfc.ActivityRef{}
	}
	return gfc.ActivityRef{Screen: v.source.screen.screen.Handle(), Allocation: v.widget.Allocation()}
}

type tableView struct {
	activity, paintedActivity             theme.TableActivity
	root, scroll, content                 nodeRef
	rootID, parentID, scrollID, contentID uint64
	decorID                               uint64
	decorEdges, edges                     [][2]uint64
	slots                                 map[gfc.TablePosition]tableSlot
	children                              map[gfc.TablePosition]uint64
	source                                tableSource
	widget                                gfc.ScreenWidget
	metrics                               theme.TableMetrics
	columns                               tableColumnLayout
	geometry                              tableGeometry
	rootSize                              vec2
	contentHeight                         int
	decor                                 nodeRef
	decorReport                           SceneReport
	gridRefresh, rowRefresh               tablePaintRefresh
	dirty, refreshing                     bool
	scrollState                           *nativeTableScrollState
}

func (s *scene) screenTableSource(scr gfc.Screen, widget int, v gfc.ScreenWidget, signal cgo.Handle) tableSource {
	return tableSource{
		owner:  s.screenTableOwner(),
		query:  s.screenTableControlQuery(scr, v),
		screen: &tableScreenSource{screen: scr, widget: widget, signal: signal},
		scroll: func(view *scene, node nodeRef, value gfc.ScreenWidget, layout tableGeometry) scrollPosition {
			selection := &value.Table.Selection
			key := controlKey{scr.Handle(), value.Allocation()}
			old := view.tree.scrollPositions[key]
			if selection.Ensure != 0 && old.request != selection.Ensure {
				old.y = layout.rows.Reveal(selection, layout.pageHeight, old.y)
				old.request, old.name = selection.Ensure, value.Name
				view.tree.scrollPositions[key] = old
			}
			view.trackScroll(node, scr.Handle(), value, selection.Ensure, int32(old.y))
			return old
		},
	}
}
