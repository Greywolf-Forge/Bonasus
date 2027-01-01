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

type tabLayoutBox struct {
	plainSpacers            []nodeRef
	sourceScroll            gfc.PaintTarget
	content, margin, parent nodeRef
}

type tabMount struct {
	tree                              *DialogTree
	rows, scrolls, inners, inks       int
	checkedBrushes                    []*brushGlow
	brushChoices                      map[gfc.PaintTarget]*brushChoice
	brushes                           map[gfc.PaintTarget]*brushTable
	sourceScrolls                     map[gfc.PaintTarget]*tabSourceScroll
	scrollOrder                       []tabScrollProjection
	scrollRevision                    uint64
	skins                             map[uint64]*tabSkin
	windows                           map[uint64]*tabDialogWindow
	layoutBoxes                       map[gfc.PaintTarget]tabLayoutBox
	ordinary, modal, aboveHUD         nodeRef
	signal                            cgo.Handle
	nodes                             map[gfc.PaintTarget]nodeRef
	buttonCaptions                    map[gfc.PaintTarget]*attachedButtonContent
	spinners                          map[gfc.PaintTarget]*formSpinBox
	labels                            map[gfc.PaintTarget]*tabLabel
	separators                        map[gfc.PaintTarget]*tabSeparator
	panels                            map[gfc.PaintTarget]*formSurface
	targets                           map[nodeRef]buttonTarget
	help                              map[nodeRef]*staticTipTarget
	signals, buttons, surfaces, edits int
	report                            SceneReport
}

func (m *tabMount) validLayoutBox(s *scene, key gfc.PaintTarget, layout gfc.TabBoxLayout, class func(nodeRef, string) bool) bool {
	if m == nil {
		return false
	}
	box := m.layoutBoxes[key]
	owner := m.nodes[key]
	if box.sourceScroll.Owner != 0 {
		view := m.sourceScrolls[box.sourceScroll]
		if box.sourceScroll == key {
			return view != nil && view.panel != 0 && view.viewport == owner && box.parent == owner && view.content == box.content && box.margin == nil &&
				class(owner, "ScrollContainer") && class(box.content, "Control") && s.borrowedNode(box.content, "get_parent") == owner
		}
		return view != nil && owner == box.content && box.margin == nil &&
			class(box.content, "Control") && class(box.parent, "Control") &&
			s.borrowedNode(box.content, "get_parent") == box.parent
	}
	kind := "VBoxContainer"
	if layout.Horizontal {
		kind = "HBoxContainer"
	}
	if owner == nil || box.parent == nil || !class(box.content, kind) {
		return false
	}
	for _, spacer := range box.plainSpacers {
		if !class(spacer, "MarginContainer") || s.borrowedNode(spacer, "get_parent") != box.content {
			return false
		}
	}
	if layout.StyledOwner() {
		return class(box.margin, "MarginContainer") && s.borrowedNode(box.content, "get_parent") == box.margin &&
			s.borrowedNode(box.margin, "get_parent") == box.parent && (owner == box.content || owner == box.parent)
	}
	return box.margin == nil && s.borrowedNode(box.content, "get_parent") == box.parent && (owner == box.content || owner == box.parent)
}

func (m *tabMount) ownsFocus(s *scene) bool {
	focus := s.focusOwner(m.ordinary)
	return focus != nil && (focus == m.ordinary || focus == m.modal ||
		s.integer(m.ordinary, "is_ancestor_of", focus) != 0 ||
		m.aboveHUD != nil && s.integer(m.aboveHUD, "is_ancestor_of", focus) != 0 ||
		m.modal != nil && s.integer(m.modal, "is_ancestor_of", focus) != 0)
}

func (t *DialogTree) recordTabMount() {
	m := t.tabMount
	if m == nil {
		return
	}
	m.rows, m.scrolls, m.inners, m.inks = len(t.textListRows), len(t.textListScrolls), len(t.tableInners), len(t.tableInks)
	m.targets = maps.Clone(t.buttonTargets)
	m.help = maps.Clone(t.staticTips.targets)
	m.signals, m.buttons = len(t.textSignals), len(t.buttons)
	m.surfaces, m.edits = len(t.formSurfaces), len(t.edits)

	for _, speaker := range t.speakers {
		speaker.mount = m
	}
	for i := range t.projections {
		t.projections[i].mount = m
	}
	m.report = t.report
	m.report.Tabs = slices.Clone(t.report.Tabs)
	m.report.Textures = slices.Clone(t.report.Textures)
	m.report.PendingGraphics = slices.Clone(t.report.PendingGraphics)
}

func (t *DialogTree) validateTabMount(frame *gfc.Frame) error {
	m := t.tabMount
	if m == nil {
		if len(frame.MountedDialogIDs()) == 0 {
			return nil
		}
		return fmt.Errorf("cannot preserve missing native Tab mount")
	}
	s := scene{w: t.window, tree: t}
	for _, v := range m.sourceScrolls {
		if v != nil && v.client != nil && v.client.configured && !v.client.checkChildren(&s) {
			return fmt.Errorf("cannot preserve changed source ScrollPanel inventory: %v", s.err)
		}
	}
	class := func(node nodeRef, kind string) bool {
		return node != nil && s.err == nil && s.integer(node, "is_class", kind) != 0
	}
	valid := class(m.ordinary, "Control") && (m.modal == nil || class(m.modal, "Control")) &&
		(m.aboveHUD == nil || class(m.aboveHUD, "Control") && s.borrowedNode(m.aboveHUD, "get_parent") == t.root) &&
		m.signals >= 0 && m.signals <= len(t.textSignals) && m.buttons >= 0 && m.buttons <= len(t.buttons) &&
		m.rows >= 0 && m.rows <= len(t.textListRows) && m.scrolls >= 0 && m.scrolls <= len(t.textListScrolls) && m.inners >= 0 && m.inners <= len(t.tableInners) &&
		m.inks >= 0 && m.inks <= len(t.tableInks) &&
		m.surfaces >= 0 && m.surfaces <= len(t.formSurfaces) && m.edits >= 0 && m.edits <= len(t.edits) && len(t.tabRoots) == len(frame.MountedDialogIDs())
	for _, tab := range t.tabs {
		valid = valid && class(tab, "TabContainer")
	}
	count, layouts, pages := 0, 0, 0
	modal, aboveHUD := false, false
	for _, id := range frame.MountedDialogIDs() {
		d, _ := frame.Dialog(id)
		modal, aboveHUD = modal || d.Modal, aboveHUD || d.AboveInterface
		if d.Native == nil {
			pages++
			p := t.pages[id]
			valid = valid && p != nil && class(p.node, "TabContainer")
			valid = valid && m.validTabSkin(&s, id, p.node, class)
			valid = valid && m.validDialogWindow(&s, id, t.tabRoots[id], p.node, d, class)
		}
		valid = valid && class(t.tabRoots[id], "Control")
		boxes := gfc.TabBoxLayouts(d.Nodes)
		for i, n := range d.Nodes {
			count++
			key := gfc.PaintTarget{Owner: id, Index: i}
			if boxes[i].Active {
				layouts++
				valid = valid && m.validLayoutBox(&s, key, boxes[i], class)
			}
			node := m.nodes[key]
			if n.Kind == "Label" && n.NamedStyle.Name != "" {
				valid = valid && m.validLabel(key, class)
			} else if m.layoutBoxes[key].sourceScroll.Owner != 0 {
				valid = valid && class(node, "Control")
			} else {
				valid = valid && class(node, widgetClass[n.Kind])
			}
			if n.Kind == "Button" {
				valid = valid && t.validButtonCaption(&s, key, class)
				if valid && m.buttonCaptions[key].text {
					s.err = t.window.validateOrdinaryButtonCaption(n.NamedStyle, n.Text)
				}
			}
			if n.Kind == "Spinner" {
				valid = valid && m.validSpinner(key, class)
			}
			if n.Kind == "HSeparator" || n.Kind == "VSeparator" {
				bar := m.separators[key]
				valid = valid && bar != nil && bar.frame == node && bar.separator != nil
			}
			if n.Kind == "TitledPanel" || n.Kind == "Panel" {
				valid = valid && m.validPanel(key, class)
			}
			if n.Kind == "Edit" {
				e := t.tabEdits[key]
				valid = valid && e != nil && e.node == node
			}
			switch n.Kind {
			case "DropDown", "CheckBox", "RadioButton", "HSlider", "VSlider":
				c := t.tabValues[key]
				if c == nil || c.node != node || c.reportIndex < -1 || c.reportIndex >= len(t.tabControls) {
					valid = false
					continue
				}
				toggle := n.Kind == "CheckBox" || n.Kind == "RadioButton"
				valid = valid && c.checkbox == toggle && (c.radio != nil) == (n.Kind == "RadioButton") && c.vertical == (n.Kind == "VSlider")
				if toggle {
					valid = valid && t.validTabToggle(&s, key, c, class)
				}
				if n.Kind == "DropDown" {
					valid = valid && c.dropdown && int(c.maximum) == len(n.Items)-1
					if n.NamedStyle.Name != "" {
						valid = valid && c.combo != nil && c.combo.node == node && c.combo.valid(&s, class)
					}
				} else if !toggle {
					valid = valid && c.minimum == n.Minimum && c.maximum == n.Maximum && class(c.allocation, "Control") && s.borrowedNode(node, "get_parent") == c.allocation && c.sliderStyle == n.NamedStyle && c.slider != nil && c.slider.control == c && c.slider.valid(&s, class)
				}
				if c.reportIndex >= 0 {
					valid = valid && t.tabControls[c.reportIndex].node == node
				}
				if c.radio != nil {
					found := false
					for _, member := range c.radio.members {
						if member == nil || member.radio != c.radio || !member.checkbox || !class(member.node, "CheckBox") || !t.validTabToggle(&s, member.key, member, class) {
							valid = false
							break
						}
						found = found || member == c
					}
					valid = valid && found
				}
			}
		}
	}
	valid = valid && pages == len(t.tabs) && count == len(m.nodes) && layouts == len(m.layoutBoxes) && modal == (m.modal != nil) && aboveHUD == (m.aboveHUD != nil)
	if m.signal != 0 {
		target := m.signal.Value().(*signalTarget)
		valid = valid && target.tree == t && target.frame == t.frame
	}
	valid = valid && m.validSourceScrolls(&s, frame, class)
	if s.err != nil {
		return s.err
	}
	if !valid {
		return fmt.Errorf("cannot safely preserve native Tab input: receiver inventory is incomplete or inconsistent")
	}
	return nil
}

func (t *DialogTree) prepareRetainedTabs(previous *DialogTree) {
	m := previous.tabMount
	t.tabs = slices.Clone(previous.tabs)
	t.pages = previous.pages
	t.tabRoots = previous.tabRoots
	t.tabEdits, t.tabValues = previous.tabEdits, previous.tabValues
	t.tabControls = slices.Clone(previous.tabControls)
	t.buttonTargets = maps.Clone(m.targets)

	t.staticTips.targets = maps.Clone(m.help)
	t.buttons = slices.Clone(previous.buttons[:m.buttons])
	t.formSurfaces = slices.Clone(previous.formSurfaces[:m.surfaces])
	t.edits = slices.Clone(previous.edits[:m.edits])
	for _, spin := range previous.spinControls {
		if spin.key.Owner != 0 {
			t.spinControls = append(t.spinControls, spin)
		}
	}
	t.report.Dialogs, t.report.Widgets = m.report.Dialogs, m.report.Widgets
	t.report.Tabs = slices.Clone(m.report.Tabs)
	t.report.Textures = slices.Clone(m.report.Textures)
	t.report.PendingGraphics = slices.Clone(m.report.PendingGraphics)
}

func (t *DialogTree) applyRetainedTabPaint(previous *DialogTree) error {
	s := scene{w: t.window, tree: t, previous: previous}
	if !t.frame.PaintTabsSince(previous.frame, func(key gfc.PaintTarget, paint gfc.TabPaint) {
		t.applyTabPaint(&s, previous.tabMount, previous, key, paint)
	}) {
		return fmt.Errorf("Tab layout changed during paint rebuild")
	}

	if s.err == nil {
		s.err = previous.tabMount.refreshSourceScrolls(&s, t.frame)
	}
	return errors.Join(s.err, previous.inputError)
}

func (t *DialogTree) commitRetainedTabs(previous *DialogTree) {
	m := previous.tabMount
	t.textSignals = append(slices.Clone(previous.textSignals[:m.signals]), t.textSignals...)
	previous.textSignals = previous.textSignals[m.signals:]
	t.tabMount, previous.tabMount = m, nil

	m.tree = t

	left := previous.speakers[:0]
	for _, speaker := range previous.speakers {
		if speaker.mount == m {
			t.speakers = append(t.speakers, speaker)
		} else {
			left = append(left, speaker)
		}
	}
	clear(previous.speakers[len(left):])
	previous.speakers = left
	for _, row := range previous.textListRows[:m.rows] {
		row.tree = t
	}
	for _, scroll := range previous.textListScrolls[:m.scrolls] {
		scroll.tree = t
	}
	t.textListRows = append(slices.Clone(previous.textListRows[:m.rows]), t.textListRows...)
	t.textListScrolls = append(slices.Clone(previous.textListScrolls[:m.scrolls]), t.textListScrolls...)
	t.tableInners = append(slices.Clone(previous.tableInners[:m.inners]), t.tableInners...)
	t.tableInks = append(slices.Clone(previous.tableInks[:m.inks]), t.tableInks...)
	previous.textListScrolls = previous.textListScrolls[m.scrolls:]
	previous.textListRows = previous.textListRows[m.rows:]
	previous.tableInners = previous.tableInners[m.inners:]
	previous.tableInks = previous.tableInks[m.inks:]
	for _, spin := range m.spinners {
		spin.tree = t
	}
	if m.signal != 0 {
		target := m.signal.Value().(*signalTarget)
		target.tree, target.frame = t, t.frame
	}
}
