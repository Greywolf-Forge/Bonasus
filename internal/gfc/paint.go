package gfc

import "maps"

type PaintTarget struct {
	tabBoxLayout    bool
	tabBrush        bool
	tabEditPolicy   bool
	tabSliderWidth  bool
	tabAvailability bool
	help            bool
	Owner           uint64
	Index           int
}

type ControlSource struct{ mark byte }

type TabPaint struct {
	EditReplacement             uint64
	Brush                       CellAddress
	BoxLayout                   *TabBoxLayout
	LabelDefaultSize            bool
	SpinValue                   float32
	Kind, Text                  string
	NoAcquire                   bool
	Availability                bool
	HideBeforePresent           bool
	Disabled                    bool
	Value                       int32
	RadioChoice, RadioSelection int32
	Source                      *ControlSource
}

const activeTabIndex = -2

func (o *Owner) setTabPage(id uint64, page int32, source *ControlSource, public bool) error {
	d, err := o.edit(id)
	if err != nil {
		return err
	}

	if public && d.enabled() {
		d.pageHideGeneration++
	}
	d.ActiveTab = page
	d.PageRevision++
	o.recordPaint(PaintTarget{Owner: id, Index: activeTabIndex}, source)
	return nil
}

func (f *Frame) TabControlKind(key PaintTarget) string {
	if f != nil {
		if d := f.dialogs[key.Owner]; d != nil && key.Index >= 0 && key.Index < len(d.Nodes) {
			return d.Nodes[key.Index].Kind
		}
	}
	return ""
}

func (f *Frame) TabFocusSince(previous *Frame) (PaintTarget, bool) {
	if f == nil || f.focusRevision == 0 || f.SameOwner(previous) && previous.revision >= f.focusRevision {
		return PaintTarget{}, false
	}
	key := f.tabFocus
	d := f.dialogs[key.Owner]
	if !d.enabled() || d.Nodes[key.Index].Disabled || len(f.forms) != 0 {
		return PaintTarget{}, false
	}
	for id, dialog := range f.dialogs {
		if dialog.enabled() && dialog.Modal && (!d.Modal || id > key.Owner) {
			return PaintTarget{}, false
		}
	}
	return key, true
}

type paintRevision struct {
	revision      uint64
	controlSource *ControlSource
}

func (s *Screen) retainedLeaf(pos int) bool {
	w := &s.Widgets[pos]
	switch w.Kind {
	case "Label", "ActionText", "Panel", "StackedBar":
	default:
		return false
	}
	if w.Name == "" || w.AutoPlaced || s.Focus == w.Name || w.EndTurnButton || w.EndTurnText || s.table(w.Parent) != nil {
		return false
	}
	for i := pos + 1; i < len(s.Widgets); i++ {
		if s.Widgets[i].Parent == w.Name {
			return false
		}
	}
	return true
}

func (s *Screen) canRepaintLabel(pos int, replacement ScreenWidget) bool {
	old := s.Widgets[pos]
	old.Text, old.Hidden, old.allocation, old.incarnation = replacement.Text, replacement.Hidden, 0, 0
	return old == replacement && s.retainedLeaf(pos)
}

func (o *Owner) repaint(screen uint64, index int) {
	if o.hierarchyDirty {
		return
	}
	if start, shifted := o.shiftedLeaves[screen]; shifted && index >= start {

		name := o.screenChanges[screen].Widgets[index].Name
		base := o.view.Load().screens[screen]
		var found bool
		index, found = base.named[name]
		if !found {
			o.hierarchyDirty = true
			return
		}
	}
	o.recordPaint(PaintTarget{Owner: screen, Index: index}, nil)
}

func (o *Owner) rebuildTabs() {
	o.tabsDirty = true
	o.hierarchyDirty = true
}

func (o *Owner) recordPaint(target PaintTarget, source *ControlSource) {
	if o.tabsDirty || o.hierarchyDirty && o.pending[target.Owner] == nil {
		return
	}
	if o.paint == nil {
		o.paint = make(map[PaintTarget]*ControlSource)
	}
	o.paint[target] = source
}

func (f *Frame) publishPaint(base *Frame, o *Owner) {
	if base != nil && o.rootCandidate != 0 && len(o.screenChanges) == 1 && len(o.pending) == 0 && len(f.forms) == 0 {
		f.rootCandidate = o.rootCandidate
	}
	if base == nil || o.tabsDirty {
		f.tabRevision, f.fullRevision = f.revision, f.revision
		return
	}
	f.tabRevision = base.tabRevision
	if o.hierarchyDirty || !f.sameScreenLayout(base, o) {
		f.fullRevision = f.revision
		if len(f.dialogs) == 0 {
			return
		}

		for key, change := range base.paint {
			if f.dialogs[key.Owner] != nil {
				f.rememberPaint(key, change)
			}
		}
	} else {
		f.fullRevision = base.fullRevision
		f.paint = maps.Clone(base.paint)
	}
	for key, source := range o.paint {
		if f.fullRevision != f.revision || f.dialogs[key.Owner] != nil {
			f.rememberPaint(key, paintRevision{revision: f.revision, controlSource: source})
		}
	}
}

func (f *Frame) rememberPaint(key PaintTarget, change paintRevision) {
	if f.paint == nil {
		f.paint = make(map[PaintTarget]paintRevision)
	}
	f.paint[key] = change
}

func (f *Frame) sameScreenLayout(base *Frame, o *Owner) bool {

	for id, first := range o.shiftedLeaves {
		before, after := base.screens[id].Widgets, f.screens[id].Widgets
		for i := first; i < len(after); i++ {
			if before[i].Name != after[i].Name || (after[i].Name == "" && before[i].allocation != after[i].allocation) {
				f.labelOrder = f.movedRootLabels(base, o, id)
				return false
			}
		}
	}

	for key := range o.paint {
		before := base.screens[key.Owner]
		if !key.help && before != nil && before.Widgets[key.Index].Hidden != f.screens[key.Owner].Widgets[key.Index].Hidden {
			return false
		}
	}
	return true
}

func (f *Frame) PaintSince(previous *Frame, help func(uint64, HelpArea), screen func(PaintTarget, ScreenWidget), tab func(PaintTarget, TabPaint)) bool {
	if !f.SameOwner(previous) || f.fullRevision == 0 || previous.revision < f.fullRevision || previous.revision > f.revision {
		return false
	}
	return f.visitPaint(previous, help, screen, tab)
}

func (f *Frame) PaintTabsSince(previous *Frame, tab func(PaintTarget, TabPaint)) bool {
	if !f.SameOwner(previous) || f.tabRevision == 0 || previous.revision < f.tabRevision || previous.revision > f.revision {
		return false
	}
	return f.visitPaint(previous, nil, nil, tab)
}

func (f *Frame) visitPaint(previous *Frame, help func(uint64, HelpArea), screen func(PaintTarget, ScreenWidget), tab func(PaintTarget, TabPaint)) bool {
	var layouts map[uint64][]TabBoxLayout
	for key, change := range f.paint {
		if change.revision <= previous.revision {
			continue
		}
		if d := f.dialogs[key.Owner]; d != nil {
			if key.tabBrush {
				section := d.Tool.Sections[key.Index]
				cell, ok := section.choice()
				if !ok {
					return false
				}
				tab(PaintTarget{Owner: key.Owner, Index: section.Node}, TabPaint{Kind: "BrushChoice", Brush: cell})
				continue
			}
			if key.Index == activeTabIndex {
				before := previous.dialogs[key.Owner]
				tab(key, TabPaint{Kind: "ActiveTab", Value: d.ActiveTab, Source: change.controlSource, HideBeforePresent: before != nil && d.pageHideGeneration != before.pageHideGeneration})
				continue
			}
			if key.Index == -1 {
				var visible int32
				if d.enabled() {
					visible = 1
				}
				before := previous.dialogs[key.Owner]
				tab(key, TabPaint{Kind: "DialogVisibility", Value: visible, HideBeforePresent: before != nil && d.rootHideGeneration != before.rootHideGeneration})
				continue
			}
			n := d.Nodes[key.Index]
			if key.tabBoxLayout {
				key.tabBoxLayout = false
				if layouts == nil {
					layouts = make(map[uint64][]TabBoxLayout)
				}
				if layouts[key.Owner] == nil {
					layouts[key.Owner] = TabBoxLayouts(d.Nodes)
				}
				tab(key, TabPaint{Kind: n.Kind, BoxLayout: &layouts[key.Owner][key.Index]})
			} else if key.tabEditPolicy {
				key.tabEditPolicy = false
				tab(key, TabPaint{Kind: "EditInputPolicy", Disabled: n.NoMouseHit || n.NoFocusAcquisition, NoAcquire: n.NoFocusAcquisition})
			} else if key.tabSliderWidth {
				key.tabSliderWidth = false
				tab(key, TabPaint{Kind: "SliderWidth", Value: n.SliderWidth})
			} else if key.tabAvailability {
				key.tabAvailability = false
				tab(key, TabPaint{Kind: n.Kind, Availability: true, Disabled: n.Disabled})
			} else {
				p := TabPaint{EditReplacement: n.EditReplacement, Kind: n.Kind, Text: n.Text, Value: n.Value, Source: change.controlSource, LabelDefaultSize: n.LabelDefaultSize()}
				if n.Spin != nil {
					p.SpinValue = n.Spin.Value
				}
				if n.Kind == "RadioButton" {
					p.RadioChoice = n.RadioChoice
					p.RadioSelection = d.Nodes[n.RadioGroup].RadioSelection
				}
				tab(key, p)
			}
		} else if s := f.screens[key.Owner]; (screen != nil || help != nil) && s.Active {
			if key.help {
				help(key.Owner, s.Help)
			} else {
				w := s.Widgets[key.Index]
				w.detachEdit()
				screen(key, w)
			}
		}
	}
	return true
}
