//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"image"
	"math"
	"runtime/cgo"
	"slices"
	"time"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type ChoiceCell struct {
	Label    string
	Values   []string
	Selected int
	ReadOnly bool
}

type ChoiceTable struct {
	SettingsTitle       string
	Settings            []ChoiceSetting
	ApplySetting        func(int, int) (refreshEdit func() (string, error), err error)
	Sections            []ChoiceChecks
	SectionsMapped      func(ChoiceCheckBounds)
	Ready               func() error
	Menu                *MainStart
	FooterMapped        func(MainStartBounds)
	Mapped              func(panel [4]float32, columns [][4]float32, rowPitch float32)
	Title, Back, Accept string
	Columns             []string
	Weights             []uint8
	RowAction           *ChoiceRowAction
	Rows                int
	VisibleRows         func() int
	Row                 func(int) []ChoiceCell
	Change              func(row, column, value int) error
}

type choicePanel struct {
	parent, skin nodeRef
	rect         gfc.Rect
	title        string
}

func (s *scene) paintChoicePanel(p *choicePanel, style theme.Style, rect gfc.Rect) error {
	if rect == p.rect || rect.Width <= 0 || rect.Height <= 0 {
		return s.err
	}
	if p.skin != nil && rect.Width == p.rect.Width && rect.Height == p.rect.Height {
		s.place(p.skin, rect)
	} else {
		skin, err := s.menuPanel(p.parent, style, rect, p.title)
		if err != nil {
			return err
		}
		s.set(p.parent, "move_child", skin, 0)
		if p.skin != nil {
			C.x5_scene_destroy(s.w.native, unsafe.Pointer(p.skin))
		}
		p.skin = skin
	}
	p.rect = rect
	return s.err
}

func (w *Window) ChooseTable(t ChoiceTable) (accepted bool, err error) {
	if err = w.check(); err != nil {
		return false, err
	}
	if len(t.Columns) == 0 || t.Menu == nil || len(t.Columns) != len(t.Weights) || t.Rows <= 0 {
		return false, errors.New("invalid choice table dimensions")
	}
	var parent unsafe.Pointer
	var f C.x5_win_error
	if C.x5_scene_parent(w.native, &parent, &f) == 0 {
		return false, errors.New(C.GoString(&f.text[0]))
	}
	s := scene{w: w}
	root := s.add(nodeRef(parent), "Control")
	if s.err != nil {
		return false, s.err
	}
	scrollTree := &DialogTree{root: root, window: w}
	previousScrollOwner := w.menuScrollOwner
	w.menuScrollOwner = scrollTree
	q := gfc.NewInbox()
	token := cgo.NewHandle(&signalTarget{inbox: q})
	var bindings []cgo.Handle
	live := true
	defer func() {
		live = false
		scrollTree.retired = true
		w.menuScrollOwner = previousScrollOwner
		C.x5_scene_destroy(w.native, unsafe.Pointer(root))
		for _, v := range scrollTree.menuScrolls {
			err = errors.Join(err, v.client.closeChildren(w))
		}
		for _, h := range scrollTree.textSignals {
			h.Delete()
		}
		for _, h := range bindings {
			h.Delete()
		}
		token.Delete()
	}()
	listen := func(n nodeRef, signal string, use func()) {
		h := cgo.NewHandle(func(string) { use() })
		bindings = append(bindings, h)
		s.listenText(n, signal, false, h)
	}
	observeCombo := func(n nodeRef, signal string, use func(*scene) error) {
		s.noticeRetained(n, signal, func() {
			if !live || s.err != nil {
				return
			}
			callErr := use(&s)
			s.err = errors.Join(s.err, callErr)
		}, func(h cgo.Handle) { bindings = append(bindings, h) })
	}
	place := func(n nodeRef, x, y, width, height int32) {
		s.place(n, gfc.Rect{X: x, Y: y, Width: width, Height: height})
	}

	s.set(root, "set_anchors_and_offsets_preset", 15)
	frame := s.add(root, "Control")
	s.set(frame, "set_anchors_and_offsets_preset", 15)
	for side, offset := range []int{20, 20, -20, -72} {
		s.set(frame, "set_offset", side, float64(offset))
	}
	style, err := t.Menu.theme.MapSelectorPanel()
	if err != nil {
		return false, err
	}
	if style == nil {
		return false, errors.New("Custom Game requires Panel_Main_Style")
	}
	rowStyle, err := t.Menu.theme.StagingRowPanel()
	if err != nil {
		return false, err
	}
	if rowStyle == nil {
		return false, errors.New("Custom Game requires Panel_StagingRoom_Style")
	}
	headingStyle, err := t.Menu.theme.Heading()
	if err != nil {
		return false, err
	}
	heading, err := s.menuHeading(frame, t.Title, headingStyle)
	if err != nil {
		return false, err
	}
	measures := make([]gfc.BoxMeasure, len(t.Columns))
	for i, weight := range t.Weights {
		measures[i] = gfc.BoxMeasure{Maximum: math.MaxInt32, Weight: weight, Expand: true}
	}

	const splitRatio = 0.42
	split := s.add(frame, "Control")
	s.set(split, "set_anchors_and_offsets_preset", 15)
	upper := s.add(split, "Control")
	s.set(upper, "set_clip_contents", true)
	sectionPanel, sectionBody, sectionScroll, err := t.Menu.theme.SetupPanels()
	if err != nil {
		return false, err
	}
	sectionRoot := s.add(split, "Control")
	splitStyle, err := t.Menu.theme.VerticalSplit()
	if err != nil {
		return false, err
	}
	var splitHandles [3]nodeRef
	lower := s.add(sectionRoot, "ScrollContainer")
	s.set(lower, "set_follow_focus", true)
	s.set(lower, "set_horizontal_scroll_mode", 0)
	redrawRows := false
	checks, err := s.menuChecks(lower, t, sectionBody, sectionScroll, listen, observeCombo, &bindings, token, func() { redrawRows = true })
	if err != nil {
		return false, err
	}
	win := s.borrowedNode(root, "get_window")

	margin, err := rowStyle.FormMargin()
	if err != nil {
		return false, err
	}
	type item struct {
		selectNode, caption nodeRef
		face                *tabComboFace
		text                menuHeading
	}
	labelStyle, err := t.Menu.theme.StandardLabel()
	if err != nil {
		return false, err
	}

	cellStyle, err := rowStyle.FlatCombo()
	if err != nil {
		return false, err
	}
	cellHeight, err := cellStyle.ComboHeight()
	if err != nil {
		return false, err
	}
	var actionPaint rowActionPaint
	var actionNodes []nodeRef
	var actionVisuals []*buttonVisual
	if t.RowAction != nil {
		actionPaint, err = s.rowActionPaint(t.Menu, t.RowAction)
		if err != nil {
			return false, err
		}

		w := int32(actionPaint.size.X)
		measures = append([]gfc.BoxMeasure{{Minimum: w, Preferred: w, Maximum: w}}, measures...)
	}
	bodyHeight := max(cellHeight, int32(actionPaint.size.Y))
	rowHeight := bodyHeight + int32(margin[1]+margin[3])
	tips := &scrollTree.staticTips
	panels := make([]choicePanel, t.Rows)
	children := make([][]item, t.Rows)
	draw := func(row int) error {
		cells := t.Row(row)
		if len(cells) != len(t.Columns) {
			return fmt.Errorf("choice row %d has %d columns", row, len(cells))
		}
		for col, c := range cells {
			pair := &children[row][col]
			s.set(pair.caption, "set_visible", c.Label != "")
			if c.Label != "" {
				h, err := s.updateMenuHeading(pair.text, pair.caption, c.Label, labelStyle)
				if err != nil {
					return err
				}
				pair.text = h
				s.place(h.clip, gfc.Rect{Y: (cellHeight - h.height) / 2, Width: h.width, Height: h.height})
			}
			tips.bindControlHelp(&s, pair.caption, t.Menu.theme.Panel, c.Label)
			s.set(pair.selectNode, "set_visible", len(c.Values) > 0)
			if len(c.Values) == 0 && pair.face == nil {
				continue
			}
			if len(c.Values) > 0 && (c.Selected < 0 || c.Selected >= len(c.Values)) {
				return fmt.Errorf("invalid selection in row %d column %d", row, col)
			}
			if pair.face == nil || !slices.Equal(pair.face.items, c.Values) {
				s.set(pair.selectNode, "clear")
				for _, v := range c.Values {
					s.set(pair.selectNode, "add_item", v)
				}
				values := slices.Clone(c.Values)
				if pair.face == nil {
					size := s.observedRect(pair.selectNode)
					face, err := s.paintComboFace(pair.selectNode, cellStyle, values, c.ReadOnly, [2]int32{int32(size[2]), int32(size[3])})
					if err != nil {
						return err
					}
					pair.face = face
					face.bindChoice(observeCombo)
				} else {
					if err := pair.face.list.bindItems(&s, len(values)); err != nil {
						return err
					}
					pair.face.items = values
				}
			}
			if len(c.Values) == 0 {
				tips.bindControlHelp(&s, pair.selectNode, t.Menu.theme.Panel, "")
				continue
			}
			tips.bindControlHelp(&s, pair.selectNode, t.Menu.theme.Panel, c.Values[c.Selected])
			s.set(pair.selectNode, "select", c.Selected)
			s.set(pair.selectNode, "set_disabled", c.ReadOnly)
			pair.face.presentCaption(&s, int32(c.Selected))
			if err := pair.face.setDisabled(&s, c.ReadOnly); err != nil {
				return err
			}
		}
		return s.err
	}

	tableStyle, err := t.Menu.theme.ButtonStyle("Table_Empty_Style")
	if err != nil {
		return false, err
	}
	if tableStyle == nil {
		return false, errors.New("staging Table_Empty style missing")
	}
	wheel, err := tableStyle.TableWheelRows()
	if err != nil {
		return false, err
	}
	model := &gfc.Table{Columns: 1, Rows: int32(t.Rows), Cells: make(map[gfc.TablePosition]gfc.TableCell), Sizing: gfc.TableSizing{ColumnMode: gfc.TableColumnsWeighted, RowMode: gfc.TableRowsFirstRow}}
	for i := range panels {
		line := s.add(upper, "Control")
		panels[i].parent = line
		model.Cells[gfc.TablePosition{Row: int32(i)}] = gfc.TableCell{Kind: gfc.TableControl, Control: uint64(s.integer(line, "get_instance_id")), ControlName: "StagingRoom"}
	}

	query := func(gfc.TableCell) (image.Point, error) { return image.Pt(0, int(rowHeight)), nil }
	rootSize := s.observedRect(root)
	value := gfc.ScreenWidget{Name: "StagingRoom", NamedStyle: *tableStyle, Table: model, SelectionDisabled: true, Rect: gfc.Rect{Width: max(1, int32(rootSize[2])), Height: max(rowHeight, int32(rootSize[3]))}}
	players, err := s.newNativeTable(upper, value, query)
	if err != nil {
		return false, err
	}
	defer func() { err = errors.Join(err, players.Close()) }()
	mounted := 0
	mountRow := func() error {
		row := mounted
		line := panels[row].parent
		if t.RowAction != nil {
			button, visual, err := actionPaint.mount(&s, line, t.RowAction, row)
			if err != nil {
				return err
			}
			actionNodes = append(actionNodes, button)
			actionVisuals = append(actionVisuals, visual)
			listen(button, "pressed", func() { q.Post(gfc.Input{Dialog: uint64(row + 1), Control: len(t.Columns)}) })
			tips.bindControlHelp(&s, button, t.Menu.theme.Panel, t.RowAction.Title)
		}
		for col, label := range t.Columns {
			c := item{selectNode: s.add(line, "OptionButton"), caption: s.add(line, "Control")}
			children[row] = append(children[row], c)
			s.set(c.selectNode, "set_accessibility_name", label)
			s.set(c.caption, "set_clip_contents", true)
			s.set(c.selectNode, "set_fit_to_longest_item", false)
			s.set(c.selectNode, "set_clip_text", true)
			s.listen(c.selectNode, uint64(row+1), col, "DropDown", token)
		}
		mounted++
		return draw(row)
	}

	visible := t.Rows
	if t.VisibleRows != nil {
		visible = t.VisibleRows()
		if visible < 1 || visible > t.Rows {
			return false, errors.New("invalid visible roster size")
		}
	}
	first := visible
	if rootSize[3] > float32(rowHeight) {
		first = min(first, int(splitRatio*float64(rootSize[3]))/int(rowHeight)+2)
	}
	for row := range t.Rows {
		pos := gfc.TablePosition{Row: int32(row)}
		players.keepNode(model.Cells[pos].Control)
		s.set(upper, "remove_child", panels[row].parent)
		if row < first {
			if err := mountRow(); err != nil {
				return false, err
			}
		}
		if err := players.Bind(pos); err != nil {
			return false, err
		}
	}
	if visible != t.Rows {
		if err := players.ShowRows(visible); err != nil {
			return false, err
		}
	}
	if err := players.BindScrollPresentation(); err != nil {
		return false, err
	}
	scroll := s.objectByID(players.view.scrollID)

	s.set(scroll, "set_vertical_scroll_mode", 2)
	content := panels[0].parent

	footer := t.Menu.present(&s, root, ChoicePage{Back: t.Back, Mapped: t.FooterMapped},
		&menuConfirmation{t.Accept, true}, listen, func(i int) { q.Post(gfc.Input{Control: i}) })
	if s.err != nil {
		return false, s.err
	}

	dirty := true
	invalidate := func() { dirty = true }
	syncRows := func() error {
		for i := range t.Settings {
			pick := &t.Settings[i]
			if pick.Refresh != nil {
				if err := pick.refresh(&s, checks.picks[i], checks.combos[i]); err != nil {
					return err
				}
			}
		}
		if t.VisibleRows != nil {
			next := t.VisibleRows()
			if next != visible {
				if err := players.ShowRows(next); err != nil {
					return err
				}
				visible = next
				dirty = true
			}
		}
		return nil
	}
	listen(frame, "resized", invalidate)
	listen(content, "resized", invalidate)
	listen(lower, "resized", invalidate)
	listen(sectionRoot, "resized", invalidate)
	for _, body := range checks.panels {
		listen(body, "item_rect_changed", invalidate)
	}
	outer := choicePanel{parent: frame}
	lowerPaint := choicePanel{parent: sectionRoot}
	sectionPaint := make([]choicePanel, len(checks.panels))
	for i := range sectionPaint {
		sectionPaint[i].parent = checks.canvas
		sectionPaint[i].title = checks.titles[i]
	}
	scrollReady := func() [2]bool {
		b := players.scrollPresentation
		c := scrollTree.menuScrolls[0].client
		return [2]bool{b.enabled(), c.validated && !c.dirty && c.presentation[1] != nil && c.presentation[1].enabled()}
	}
	reportSections := func() {
		if t.SectionsMapped == nil {
			return
		}
		b := checks.bounds(&s, upper, sectionRoot)
		b.Divider, b.Up, b.Down = s.observedRect(splitHandles[0]), s.observedRect(splitHandles[1]), s.observedRect(splitHandles[2])
		b.PaneVisible = [2]bool{s.integer(scroll, "is_visible_in_tree") != 0, s.integer(lower, "is_visible_in_tree") != 0}
		b.VerticalOffset = [2]int{s.integer(scroll, "get_v_scroll"), s.integer(lower, "get_v_scroll")}
		b.ScrollReady = scrollReady()
		b.VerticalBars[0] = s.observedRect(s.objectByID(players.scrollPresentation.barID))
		if v := scrollTree.menuScrolls[0].client.bars[1]; v != nil {
			b.VerticalBars[1] = s.observedRect(v)
		}
		t.SectionsMapped(b)
	}
	arrange := func() error {
		dirty = false
		bounds := s.observedRect(frame)
		size := [2]int32{int32(bounds[2]), int32(bounds[3])}
		if size[0] <= 0 || size[1] <= 0 {
			return s.err
		}
		if size[0] != outer.rect.Width || size[1] != outer.rect.Height {
			if err := s.paintChoicePanel(&outer, *style, gfc.Rect{Width: size[0], Height: size[1]}); err != nil {
				return err
			}

			height := heading.place(&s, gfc.Rect{X: 20, Y: 20, Width: max(0, size[0]-40), Height: max(0, size[1]-40)})
			for side, offset := range []int{20, 20 + height + int(t.Menu.theme.VSpacing), -20, -20} {
				s.set(split, "set_offset", side, float64(offset))
			}
		}
		box := s.observedRect(sectionRoot)
		if box[2] > 0 && box[3] > 0 {
			rect := gfc.Rect{Width: int32(box[2]), Height: int32(box[3])}
			if rect != lowerPaint.rect {
				if err := s.paintChoicePanel(&lowerPaint, sectionPanel, rect); err != nil {
					return err
				}
				client, err := selectorBoxClient(sectionPanel, rect.Width, rect.Height)
				if err != nil {
					return err
				}
				s.place(lower, client)
			}
		}
		origin := s.observedRect(checks.canvas)
		for i, body := range checks.panels {
			box := s.observedRect(body)
			rect := gfc.Rect{X: int32(box[0] - origin[0]), Y: int32(box[1] - origin[1]), Width: int32(box[2]), Height: int32(box[3])}
			if err := s.paintChoicePanel(&sectionPaint[i], sectionBody, rect); err != nil {
				return err
			}
		}
		client := int32(s.observedRect(content)[2])
		if client <= 0 {
			return s.err
		}

		rowRect := gfc.Rect{Width: client, Height: rowHeight}
		for i := range panels[:visible] {
			if err := s.paintChoicePanel(&panels[i], *rowStyle, rowRect); err != nil {
				return err
			}
		}

		const side, gap = 14, 4
		space := int64(client) - 2*side - gap*int64(len(measures)-1)
		widths, e := gfc.AllocateBoxAxis(measures, int32(max(0, space)))
		if e != nil {
			return e
		}
		x := int32(side)
		if t.RowAction != nil {
			for _, n := range actionNodes {
				place(n, x, int32(margin[1])+(bodyHeight-int32(actionPaint.size.Y))/2, int32(actionPaint.size.X), int32(actionPaint.size.Y))
			}
			x += widths[0] + gap
			widths = widths[1:]
			if t.RowAction.Mapped != nil {
				t.RowAction.Mapped(s.observedRect(actionNodes[0]))
			}
		}
		y := int32(margin[1]) + (bodyHeight-cellHeight)/2
		for i, width := range widths {
			for _, row := range children[:mounted] {
				place(row[i].caption, x, y, width, cellHeight)
				place(row[i].selectNode, x, y, width, cellHeight)
			}
			x += width + int32(gap)
		}
		if t.Mapped != nil && s.err == nil {
			rects := make([][4]float32, len(t.Columns))
			for col, cell := range children[0] {
				node := cell.caption
				if cell.face != nil && len(cell.face.items) > 0 {
					node = cell.selectNode
				}
				rects[col] = s.observedRect(node)
			}
			var rowPitch float32
			if len(panels) > 1 {
				rowPitch = s.observedRect(panels[1].parent)[1] - s.observedRect(panels[0].parent)[1]
			}
			t.Mapped(s.observedRect(outer.skin), rects, rowPitch)
		}
		if t.SectionsMapped != nil {
			reportSections()
		}
		return s.err
	}
	ss := scene{w: w, tree: scrollTree}
	if err := ss.addMenuScroll(lower, checks.canvas, sectionScroll); err != nil {
		return false, err
	}
	sectionInsets, err := menuBoxInsets(sectionPanel, [4]int{-1, -1, -1, -1})
	if err != nil {
		return false, err
	}

	barHeight := func(m theme.TableScrollMetrics) int64 {
		middle := m.BarMiddle[1]
		shaft := max(1, int64(middle.Minimum)-int64(middle.Inset[0])-int64(middle.Inset[1]))
		return int64(m.BarArrows[1][0].Preferred[1]) + shaft + int64(m.BarArrows[1][1].Preferred[1])
	}
	topMin := int64(margin[1]+margin[3]) + max(int64(rowHeight), barHeight(players.scrollPresentation.metrics))
	bars := scrollTree.menuScrolls[0].client.metrics.Bars

	bottomMin := int64(sectionInsets[1]+sectionInsets[3]) + barHeight(bars) + int64(bars.Scroll[1])
	if topMin+bottomMin > math.MaxInt32 {
		return false, fmt.Errorf("split pane metrics exceed coordinate range")
	}
	minimum := [2]int32{int32(topMin), int32(bottomMin)}
	placeSplit, err := s.menuVerticalSplit(split, upper, sectionRoot, splitStyle, splitRatio, minimum, &splitHandles, &bindings, listen)
	if err != nil {
		return false, err
	}
	tick := time.NewTicker(time.Second / 60)
	defer tick.Stop()
	var scrollOffset [2]int32
	var lastReady [2]bool
	for s.err == nil {
		closed, e := w.Step()
		if e != nil {
			return false, e
		}
		if closed {
			return false, ErrClosed
		}
		if err := placeSplit(); err != nil {
			return false, err
		}
		if s.integer(upper, "is_visible_in_tree") != 0 {
			area := s.observedRect(upper)

			rect := gfc.Rect{X: int32(margin[0]), Y: int32(margin[1]), Width: int32(area[2]) - int32(margin[0]+margin[2]), Height: int32(area[3]) - int32(margin[1]+margin[3])}
			if rect.Width > 0 && rect.Height >= int32(players.view.metrics.RowHeight) {
				if err := players.Resize(rect); err != nil {
					return false, err
				}
				b := players.scrollPresentation
				if b.ready && !players.view.dirty && !players.view.refreshing {
					if players.view.scrollState == nil {
						if err := players.BindScrollCommands(nativeTableScrollProfile{WheelRows: wheel}); err != nil {
							return false, err
						}
					}
					if !players.view.dirty && !b.input {
						if err := players.BindScrollInput(); err != nil {
							return false, err
						}
					}
				}
			}
		}
		if err := checks.arrangeColumns(); err != nil {
			return false, err
		}
		if err := ss.refreshMenuScrolls(); err != nil {
			return false, err
		}
		if t.SectionsMapped != nil {
			offset := [2]int32{int32(s.integer(scroll, "get_v_scroll")), scrollTree.menuScrolls[0].client.offset[1]}
			ready := scrollReady()
			if offset != scrollOffset || ready != lastReady {
				lastReady = ready
				scrollOffset = offset
				reportSections()
			}
		}
		if err := paintMenuToggles(&s, win, checks.skins); err != nil {
			return false, err
		}
		if checks.editSkin != nil {
			if err := checks.editSkin.refresh(&s, s.integer(win, "has_focus") != 0); err != nil {
				return false, err
			}
		}
		if len(actionVisuals) != 0 {
			active := s.integer(win, "has_focus") != 0
			for _, b := range actionVisuals {
				b.refresh(&s, active)
			}
		}
		actions := q.Take()
		for mounted < visible {
			if err := mountRow(); err != nil {
				return false, err
			}
			dirty = true
			if len(actions) == 0 {
				break
			}
		}
		if redrawRows {
			redrawRows = false
			for i := range children[:mounted] {
				if err := draw(i); err != nil {
					return false, err
				}
			}
		}
		footer()
		if dirty {
			if err = arrange(); err != nil {
				return false, err
			}
		} else if t.Ready != nil && mounted >= visible && outer.skin != nil && players.scrollPresentation.input && s.observedRect(content)[2] > 0 && checks.arranged(&s) {

			if t.SectionsMapped != nil {
				reportSections()
			}
			ready := t.Ready
			t.Ready = nil
			readyErr := ready()

			if e := errors.Join(s.err, readyErr); e != nil {
				return false, e
			}
		}

		if s.err != nil {
			return false, s.err
		}
		for _, action := range actions {
			if action.Dialog == 0 && action.Control >= 2 {
				index := action.Control - 2
				if index >= len(t.Settings) || action.Value < 0 || int(action.Value) >= len(t.Settings[index].Values) || !t.Settings[index].Enabled {
					return false, errors.New("stale setup choice")
				}
				pick := t.Settings[index]
				if len(pick.DisabledItems) != 0 && pick.DisabledItems[action.Value] {
					return false, errors.New("unavailable setup choice")
				}
				if pick.Switch != nil {
					if pick.Switch(int(action.Value)) {
						if checks.finish != nil {
							checks.finish()
						}
						return false, s.err
					}
					continue
				}
				refreshEdit, err := t.ApplySetting(index, int(action.Value))
				if err != nil {
					return false, err
				}

				if err := syncRows(); err != nil {
					return false, err
				}
				for i := range children[:mounted] {
					if err := draw(i); err != nil {
						return false, err
					}
				}
				if refreshEdit != nil {
					text, err := refreshEdit()
					if err != nil {
						return false, err
					}
					if checks.edit != nil {
						checks.editValue.Value = text
						s.set(checks.edit, "set_text", text)
					}
				}
				continue
			}
			if action.Dialog == 0 {
				if action.Control == 1 && checks.finish != nil {
					checks.finish()
				}
				return action.Control == 1, s.err
			}
			row := int(action.Dialog - 1)
			if row < 0 || row >= visible || row >= mounted {
				return false, errors.New("stale table row")
			}
			if row < len(actionNodes) && action.Control == len(t.Columns) {
				if !t.RowAction.Enabled(row) {
					return false, errors.New("unavailable row action")
				}
				s.set(root, "set_process_mode", 4)
				s.set(root, "set_focus_behavior_recursive", 1)
				if s.err != nil {
					return false, s.err
				}
				w.menuScrollOwner = nil
				openErr := t.RowAction.Open(row)
				w.menuScrollOwner = scrollTree
				if err := openErr; err != nil {
					return false, err
				}
				s.set(root, "set_focus_behavior_recursive", 0)
				s.set(root, "set_process_mode", 0)
				s.set(actionNodes[row], "grab_focus")
				if err := draw(row); err != nil {
					return false, err
				}
				continue
			}
			if action.Control < 0 || action.Control >= len(t.Columns) {
				return false, errors.New("stale table control")
			}
			if err = t.Change(row, action.Control, int(action.Value)); err != nil {
				return false, err
			}
			if err = syncRows(); err != nil {
				return false, err
			}
			if err = draw(row); err != nil {
				return false, err
			}
		}
		<-tick.C
	}
	return false, s.err
}
