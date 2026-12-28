//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type MenuRadioTableBounds struct {
	RootID                uint64
	ScrollID, FocusID     uint64
	NativeScroll          int
	ControlIDs            []uint64
	Bounds, Viewport, Bar [4]float32
	RowHeight             int32
	Choice                int32
	Current               gfc.TableCurrentCell
	Position              gfc.TableScrollPosition
	Range                 gfc.ScrollRange
	Point                 [2]int32
	AcceptedActions       uint64
	LastActivation        gfc.ChoiceActivation

	ExecuteTransport string
}

type menuRadioTable struct {
	menu               *MainStart
	eventName          string
	table              *nativeTable
	access             *nativeTableControlsAccess
	ids                []uint64
	members            []*gfc.ChoiceMember
	group              *gfc.ChoiceGroup
	update             func(int, ChoiceRow) error
	rows               []ChoiceRow
	messages           *menuRadioMessageRoute
	lastUIToggle       gfc.ControlUIToggleResult
	primary            bool
	wheelRows          int32
	focusPending       int
	initialized, ready bool
	acceptedActions    uint64
	lastActivation     gfc.ChoiceActivation
}

func (s *scene) menuRecordTable(scope *nativeSceneScope, outer, parent nodeRef, bounds gfc.Rect, styles theme.RadioTableStyle, menu *MainStart, eventName string, rows []ChoiceRow, update func(int, ChoiceRow) error, peer *menuRadioMessageRoute) (result *menuRadioTable, err error) {
	if scope == nil || scope.window != s.w || !scope.live() {
		return nil, errNativeMessageProfile
	}
	if uint64(len(rows)) > math.MaxInt32 {
		return nil, errors.New("menu radio records exceed signed Table coordinates")
	}
	n := &menuRadioTable{menu: menu, eventName: eventName, access: &nativeTableControlsAccess{entries: make(map[gfc.TablePosition]nativeTableControlEntry)}, update: update, rows: rows, focusPending: -1, primary: peer == nil}
	n.wheelRows, err = styles.Table.TableWheelRows()
	if err != nil {
		return nil, err
	}
	model := &gfc.Table{Columns: 1, Rows: int32(len(rows)), Cells: make(map[gfc.TablePosition]gfc.TableCell),
		Sizing: gfc.TableSizing{ColumnMode: gfc.TableColumnsWeighted, RowMode: gfc.TableRowsFirstRow, PreferredRows: 13}}
	if peer != nil {

		model.Sizing.PreferredRows = 1
	}
	contents := make(map[uint64]nativeToggleContent, len(rows))
	complete := false
	defer func() {
		if complete {
			return
		}
		cleanup := s.w.newNativeSceneScope()
		for _, id := range n.ids {
			cleanup.keepNode(id)
		}
		if n.table != nil {
			err = errors.Join(err, cleanup.dependOnTable(n.table))
		}
		err = errors.Join(err, cleanup.Close())
	}()
	for i, row := range rows {
		class := "CheckBox"
		if row.Icon != "" {
			class = "Button"
		}
		child := s.make(class)
		id := uint64(s.integer(child, "get_instance_id"))
		if s.err != nil || id == 0 {
			return nil, errors.Join(s.err, errors.New("menu radio child has no actual identity"))
		}
		n.ids = append(n.ids, id)
		scope.keepNode(id)
		content := nativeToggleContent{Style: styles.Radio, Text: row.Label, trailing: row.trailing}
		if row.Icon != "" {
			content = nativeToggleContent{Style: styles.Art, Icon: row.Icon, IconSize: row.IconSize}
			s.set(child, "set_toggle_mode", true)
			s.set(child, "set_accessibility_name", row.Label)
		} else {
			s.set(child, "set_text", row.Label)
		}
		s.set(child, "set_disabled", row.Disabled)
		s.set(child, "set_mouse_filter", 0)
		if s.err != nil {
			return nil, s.err
		}
		pos := n.position(i)
		model.Cells[pos] = gfc.TableCell{Kind: gfc.TableControl, Control: id, ControlName: fmt.Sprintf("RadioChoice%d", i+1)}
		contents[id] = content

		n.access.entries[pos] = nativeTableControlEntry{Control: id, WrapperFlags: 0, ActivationPolicy: 0}
	}
	query := func(cell gfc.TableCell) (image.Point, error) {
		content, ok := contents[cell.Control]
		if !ok {
			return image.Point{}, errors.New("menu Table query lost its retained full caption")
		}
		read := scene{w: s.w}
		if read.objectByID(cell.Control) == nil {
			return image.Point{}, errors.Join(read.err, errors.New("menu Table query child retired"))
		}
		return content.query(&read)
	}
	value := gfc.ScreenWidget{Name: "MenuRadioTable", NamedStyle: styles.Table, Rect: bounds, Table: model, SelectionDisabled: true}
	n.table, err = s.newNativeTable(parent, value, query)
	if err != nil {
		return nil, err
	}
	if err = scope.dependOnTable(n.table); err != nil {
		return nil, err
	}
	if peer != nil {

		for _, id := range n.ids {
			n.table.keepNode(id)
		}
		owned := make(map[uint64]bool, len(n.ids))
		for _, id := range n.ids {
			owned[id] = true
		}
		scope.ownedNodes = slices.DeleteFunc(scope.ownedNodes, func(id uint64) bool { return owned[id] })
		n.table.afterRelease = append(n.table.afterRelease, func() {
			scope.tables = slices.DeleteFunc(scope.tables, func(d *nativeTable) bool { return d == n.table })
		})
	}
	n.messages, err = s.bindMenuRadioMessages(scope, outer, parent, n, eventName, peer)
	if err != nil {
		return nil, err
	}
	for i, id := range n.ids {
		pos := n.position(i)
		if err = n.table.BindToggle(pos, contents[id]); err != nil {
			return nil, err
		}
		member, e := n.table.NewChoiceMember(pos, int32(i+1), nativeChoiceCallbacks{
			OnUIToggle: func(choice int32) error {
				out, e := n.messages.radios[i].sendUIToggle(choice)
				n.lastUIToggle = out
				return e
			},
		})
		if e != nil {
			return nil, e
		}
		n.members = append(n.members, member)
		if n.group == nil {
			n.group, err = gfc.NewChoiceGroup(member)
		} else {
			err = member.Attach(n.group)
		}
		if err != nil {
			return nil, err
		}
		read := scene{w: s.w}
		read.noticeRetained(read.objectByID(id), "tree_exiting", func() { n.table.fail(n.messages.radios[i].retire()) }, n.table.owner().keepSignal)
		read.noticeRetained(read.objectByID(id), "pressed", func() {
			if n.table.retired || n.table.released || n.rows[i].Disabled {
				return
			}
			if _, e := n.table.current(); e != nil {
				n.table.fail(e)
				return
			}
			live, e := n.messages.admitAction(i)
			if e != nil || !live {
				n.table.fail(e)
				return
			}

			drain := s.w.withNativeCall(func() {
				n.lastActivation, e = member.ActivateAccepted(2)
				n.acceptedActions++
			})
			n.table.fail(errors.Join(e, drain))
		}, n.table.owner().keepSignal)
		if read.err != nil {
			return nil, read.err
		}
	}

	v := n.table.view
	if err = v.set(s, v.scrollID, v.rootID, "set_vertical_scroll_mode", 2); err != nil {
		return nil, err
	}
	if err = n.table.BindScrollPresentation(); err != nil {
		return nil, err
	}
	complete = true
	return n, nil
}

func (n *menuRadioTable) position(index int) gfc.TablePosition {
	return gfc.TablePosition{Row: int32(index)}
}

func (n *menuRadioTable) presentSelection(index int, initial bool) error {
	if n.eventName == nativeModButtonName {
		if err := n.menu.sound("AS2D_IF_SELECT"); err != nil {
			return err
		}
	} else if !initial {
		if err := n.menu.sound("AS2D_IF_RADIOBUTTON"); err != nil {
			return err
		}
	}
	return n.update(index, n.rows[index])
}

func enabledChoice(rows []ChoiceRow, selected int) int {
	if selected >= 0 && selected < len(rows) && !rows[selected].Disabled {
		return selected
	}
	for i := range rows {
		if !rows[i].Disabled {
			return i
		}
	}
	return -1
}

func (n *menuRadioTable) initialize(selected int) error {
	if n.initialized {
		return errors.New("menu radio Table already initialized")
	}
	n.initialized = true
	selected = enabledChoice(n.rows, selected)
	if selected < 0 {
		return nil
	}
	if err := n.group.SetValue(int32(selected + 1)); err != nil {
		return err
	}
	if n.table.retired || n.table.released {
		return nil
	}

	if n.update != nil {
		if err := n.presentSelection(selected, true); err != nil {
			return err
		}
	}
	if n.primary {
		n.focusPending = selected
	}
	return nil
}
func (n *menuRadioTable) advance(bounds gfc.Rect) (bool, error) {
	n.ready = false
	if _, err := n.table.current(); err != nil {
		return false, err
	}
	if !n.initialized {
		return false, errors.New("menu radio Table has no initial source choice")
	}
	if err := n.table.Resize(bounds); err != nil {
		return false, err
	}
	d, v, b := n.table, n.table.view, n.table.scrollPresentation
	if v.dirty || v.refreshing || b == nil || !b.ready {
		return false, nil
	}
	if v.scrollState == nil {
		if err := d.BindScrollCommands(nativeTableScrollProfile{WheelRows: n.wheelRows, Uniform: false}); err != nil {
			return false, err
		}
	}
	if v.dirty || v.refreshing || !b.ready {
		return false, nil
	}
	if !b.input {
		if err := d.BindScrollInput(); err != nil {
			return false, err
		}
	}

	if n.primary && d.childFocus == nil {
		if err := d.BindChildFocus(0x04841040, 0x80030001, n.access, n.access.ActivationPolicy, nil); err != nil {
			return false, err
		}
	}
	if n.focusPending >= 0 {
		index := n.focusPending
		n.focusPending = -1
		if err := v.scrollState.effects(func(s *scene) error {
			pos := n.position(index)
			return v.set(s, n.ids[index], v.slots[pos].id, "grab_focus")
		}); err != nil {
			return false, err
		}
	}
	if d.retired || d.released {
		return false, nil
	}
	n.ready = !v.dirty && !v.refreshing && b.ready
	return n.ready, nil
}
func (n *menuRadioTable) snapshot(s *scene) (*MenuRadioTableBounds, error) {
	d := n.table
	if _, err := d.current(); err != nil {
		return nil, err
	}
	v, b := d.view, d.scrollPresentation
	if v.scrollState == nil || d.childFocus == nil {
		return nil, errors.New("menu Table observation precedes actual binding")
	}
	current := gfc.TablePosition{Column: v.widget.Table.Selection.Column, Row: v.widget.Table.Selection.Row}
	selected, err := v.widget.Table.ChildFocusSelected(current, d.childFocus.flags)
	if err != nil {
		return nil, err
	}
	out := &MenuRadioTableBounds{
		RootID: d.rootID, ScrollID: v.scrollID, ControlIDs: append([]uint64(nil), n.ids...),
		NativeScroll: s.integer(s.objectByID(v.scrollID), "get_v_scroll"),
		Bounds:       s.observedRect(s.objectByID(d.rootID)), Viewport: s.observedRect(s.objectByID(v.scrollID)),
		RowHeight: int32(v.geometry.rowHeight), Current: gfc.TableCurrentCell{Position: current, Active: v.widget.Table.Selection.Active, Selected: selected},
		Position: v.scrollState.position, Range: b.rangeState, Point: d.childFocus.point,
		AcceptedActions: n.acceptedActions, LastActivation: n.lastActivation, ExecuteTransport: "NOT_BOUND",
	}
	if focus := s.focusOwner(s.objectByID(d.rootID)); focus != nil {
		out.FocusID = uint64(s.integer(focus, "get_instance_id"))
	}
	if n.group != nil {
		out.Choice = n.group.Value()
	}
	if b.visible {
		out.Bar = s.observedRect(s.objectByID(b.barID))
	}
	return out, s.err
}
