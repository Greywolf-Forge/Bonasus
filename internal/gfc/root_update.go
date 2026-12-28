package gfc

import (
	"maps"
	"reflect"
	"slices"
)

type RootUpdate struct {
	Help        *HelpArea
	Added       *Screen
	TogglePopup bool
	Screen      uint64
	Name        string
	Activation  uint64
	Previous    []int
	Edits       []RootEdit
}
type RootEdit struct {
	Index         int
	OldAllocation uint64
	WasHidden     bool
	WasRect       Rect
	Widget        ScreenWidget
}

func (f *Frame) RootUpdateSince(previous *Frame) *RootUpdate {
	update, _ := f.RootUpdateDecision(previous)
	return update
}

func (f *Frame) RootUpdateDecision(previous *Frame) (*RootUpdate, string) {
	if !f.SameOwner(previous) {
		return nil, "root-owner"
	}
	if f.rootCandidate == 0 {
		return nil, "root-no-candidate"
	}
	if previous.revision+1 != f.revision {
		return nil, "root-revision"
	}
	return f.compareRootScreen(previous, f.rootCandidate)
}

func (f *Frame) DisplayRootUpdate(previous *Frame) (*RootUpdate, string) {
	if !f.SameOwner(previous) || f.revision <= previous.revision ||
		f.revision == previous.revision+1 && f.rootCandidate != 0 {
		return f.RootUpdateDecision(previous)
	}
	added := f.addedScreen(previous)
	toggle := f.popupLayerToggled(previous)
	if f.fullRevision <= previous.revision || f.activitySequence != previous.activitySequence ||
		f.focusRevision != previous.focusRevision || f.tabFocus != previous.tabFocus ||
		!toggle && !f.samePopupLayer(previous) || !maps.Equal(f.dialogs, previous.dialogs) ||
		added == nil && (!slices.Equal(f.screenOrder, previous.screenOrder) || len(f.screens) != len(previous.screens)) {
		return nil, "root-publication"
	}
	var changed uint64
	for id, before := range previous.screens {
		after := f.screens[id]
		if before == nil || after == nil {
			return nil, "root-screen"
		}
		if before != after {
			if changed != 0 {
				return nil, "root-multiple-screens"
			}
			changed = id
		}
	}
	if changed == 0 {
		return nil, "root-no-candidate"
	}
	update, reason := f.compareRootScreen(previous, changed)
	if update != nil {
		update.TogglePopup = toggle
		if added != nil {
			update.Added = added.clone()
		}
	}
	return update, reason
}

func (f *Frame) compareRootScreen(previous *Frame, id uint64) (*RootUpdate, string) {
	before, after := previous.screens[id], f.screens[id]
	if before == nil || after == nil || !after.Active {
		return nil, "root-screen"
	}
	if len(before.Widgets) != len(after.Widgets) {
		return nil, "root-widget-count"
	}

	a, b := *before, *after
	a.Widgets, b.Widgets = nil, nil
	a.named, b.named = nil, nil
	a.hideLists, b.hideLists = nil, nil
	a.stagedTableItems, b.stagedTableItems = nil, nil
	a.serial = b.serial
	var help *HelpArea
	if a.Help != b.Help && a.Help.Configured && b.Help.Configured {
		currentHelp := b.Help
		help = &currentHelp
		a.Help = b.Help
	}
	if !reflect.DeepEqual(&a, &b) {
		return nil, "root-screen-state"
	}

	anonymous := make(map[uint64]int)
	children := make(map[string]bool)
	for i, w := range before.Widgets {
		if w.Name == "" {
			anonymous[w.allocation] = i
		}
		children[w.Parent] = true
	}
	update := &RootUpdate{Help: help, Screen: id, Name: after.Name, Activation: after.Activation(), Previous: make([]int, len(after.Widgets))}

	_, authoredBackground := before.named["Background"]
	lastChild := make(map[string]int)
	seen := make([]bool, len(before.Widgets))
	for i, w := range after.Widgets {
		slot, found := before.named[w.Name]
		if w.Name == "" {
			slot, found = anonymous[w.allocation]
		}
		if !found || seen[slot] {
			return nil, "root-slot"
		}
		seen[slot] = true
		update.Previous[i] = slot
		old := before.Widgets[slot]
		root := w.Parent == "" || w.Parent == "Background" && !authoredBackground
		if !root {
			if last, ok := lastChild[w.Parent]; ok && slot <= last {
				return nil, "root-child-order"
			}
			lastChild[w.Parent] = slot
		}
		if old == w {
			continue
		}
		compare := old
		fresh := old.allocation != w.allocation
		edited := false

		if compare.incarnation != w.incarnation && (children[w.Name] || w.Name == after.Focus) {
			return nil, "root-incarnation"
		}
		fixed := root && w.Name != "" && !w.AutoPlaced && !children[w.Name] && w.Name != after.Focus
		if fresh {
			if !fixed || w.EndTurnButton || w.EndTurnText {
				return nil, "root-allocation"
			}
			switch w.Kind {
			case "Label", "ActionText":
			case "Image":

				if w.Hidden || w.HelpLabel || w.ToolTip != "" {
					return nil, "root-image"
				}
				compare.incarnation = w.incarnation
				compare.Rect.X, compare.Rect.Y = w.Rect.X, w.Rect.Y
			case "Table":

				d := w.Table
				if !w.Hidden || d == nil || d.Simple || d.Header || d.SortEnabled || len(d.Cells) != 0 ||
					d.Selection.Active || len(d.Selection.Ranges) != 0 || d.Selection.Ensure != 0 {
					return nil, "root-table"
				}
				compare.incarnation = w.incarnation
			case "MultiList":

				if old.Multi == nil || w.Multi == nil {
					return nil, "root-list"
				}
				compare.Multi = w.Multi
				compare.incarnation, compare.Hidden = w.incarnation, w.Hidden
			case "Panel", "ScrollPanel":
				if !w.Hidden {
					return nil, "root-visible-panel"
				}
			default:
				return nil, "root-kind"
			}
			compare.allocation = w.allocation
			edited = true
		}
		switch w.Kind {
		case "ArtButton", "ArtCheck", "Flag":

			if fixed {
				if w.EndTurnButton {
					compare.EndState, compare.EndRevision = w.EndState, w.EndRevision
					compare.HiddenEndState, compare.HiddenEndRevision = w.HiddenEndState, w.HiddenEndRevision
				} else if w.Kind != "Flag" {

					compare.Rect.X, compare.Rect.Y = w.Rect.X, w.Rect.Y
					if w.Kind == "ArtCheck" {
						compare.Checked = w.Checked
					}
				}
				compare.incarnation, compare.Hidden = w.incarnation, w.Hidden
				edited = true
			}
		case "Label", "ActionText":
			if w.Kind == "ActionText" && fixed && !w.EndTurnText && !w.HelpLabel && w.ToolTip == "" {
				if fresh {
					compare.Rect.X, compare.Rect.Y = w.Rect.X, w.Rect.Y

					if old.Hidden && !w.Hidden {
						compare.Hidden = false
					}
				} else if w.Hidden && !old.Hidden && w.Text == old.Text {
					compare.Hidden = true
					edited = true
				}
			}
			if w.EndTurnText && root && !w.AutoPlaced && !children[w.Name] && w.Name != after.Focus {
				compare.incarnation, compare.Hidden = w.incarnation, w.Hidden
				compare.Text, compare.Rect = w.Text, w.Rect
				edited = true
				break
			}

			if w.Kind == "Label" && fixed && old.Hidden != w.Hidden && !w.HelpLabel && w.ToolTip == "" {
				compare.Hidden = w.Hidden
				edited = true
			}
			if compare.Text != w.Text || compare.incarnation != w.incarnation {
				if w.AutoPlaced || w.EndTurnText || w.Name == after.Focus || children[w.Name] || !root {
					return nil, "root-label"
				}
				edited = true
				compare.Text = w.Text
				compare.incarnation = w.incarnation
			}
		case "Panel", "ScrollPanel":
			if w.Kind == "Panel" && fixed && !fresh && w.Text == "" {
				if old.Rect != w.Rect && !w.Hidden {
					compare.Rect = w.Rect
					edited = true
				}
				if old.Hidden != w.Hidden && !w.HelpLabel && w.ToolTip == "" {
					compare.Hidden = w.Hidden
					edited = true
				}
			}
			if w.Kind == "ScrollPanel" && !w.Hidden && compare.incarnation != w.incarnation {
				return nil, "root-scroll"
			}

			compare.incarnation = w.incarnation
		case "StackedBar":
			if compare.Bar == nil || w.Bar == nil || compare.Bar.Count != w.Bar.Count {
				return nil, "root-bar"
			}
			if compare.Bar != w.Bar && !maps.Equal(compare.Bar.parts, w.Bar.parts) {
				edited = true
			}
			compare.Bar = w.Bar
			compare.incarnation = w.incarnation
		}
		if compare != w && !reflect.DeepEqual(compare, w) {
			return nil, "root-widget-state"
		}
		if edited {
			update.Edits = append(update.Edits, RootEdit{Index: i, OldAllocation: old.allocation, WasHidden: old.Hidden, WasRect: old.Rect, Widget: w})
		}
	}
	return update, ""
}
