package gfc

import (
	"bonasusx5/internal/gfc/theme"
	"cmp"
	"errors"
	"slices"
)

type Brush struct {
	ID           int32
	Help, Button string
	Checked      bool
}
type BrushList struct {
	Callback string
	Sticky   bool
	ID       int32
	Items    []Brush
}

type ToolDialog struct {
	Style  theme.Style
	Bounds Rect
	Hidden bool

	CollapseBox, Collapsed bool
	Active                 int32
	Columns                int32
	Sections               []BrushSection
}
type BrushSection struct {
	Node    int
	Columns int32
	Lists   []BrushList
}

func (s BrushSection) choice() (CellAddress, bool) {
	for i, list := range s.Lists {
		if list.Sticky {
			continue
		}
		for j, item := range list.Items {
			if item.Checked {
				return CellAddress{Row: int32(i), Ordinal: int32(j)}, true
			}
		}
	}
	return CellAddress{}, false
}

func (t *ToolDialog) clone() *ToolDialog {
	if t == nil {
		return nil
	}
	v := *t
	v.Sections = slices.Clone(t.Sections)
	for i := range v.Sections {
		s := &v.Sections[i]
		s.Lists = slices.Clone(s.Lists)
		for j := range s.Lists {
			s.Lists[j].Items = slices.Clone(s.Lists[j].Items)
		}
	}
	return &v
}

func (o *Owner) CreateTool(title string) (uint64, error) {
	id, e := o.CreateToolWithFlags(title, [2]bool{})
	if e != nil {
		return 0, e
	}
	d, e := o.edit(id)
	if e != nil {
		return 0, e
	}
	d.Tool.CollapseBox = true
	return id, o.applyNamedStyle(&d.WindowStyle, "SF_CtrlTheme_Civ4_Control_Window_ToolResize_Style")
}
func (o *Owner) CreateToolWithFlags(title string, flags [2]bool) (uint64, error) {
	id, e := o.Invoke(0, "create", []any{title, flags[0], flags[1]})
	if e != nil {
		return 0, e
	}
	d, e := o.edit(id)
	if e != nil {
		return 0, e
	}
	d.Tool = &ToolDialog{Hidden: true, Columns: 1}
	if e = o.applyNamedStyle(&d.Tool.Style, "SF_CtrlTheme_Civ4_Control_Table_AltEmptyScroll_Style"); e != nil {
		return 0, e
	}
	return id, nil
}
func (o *Owner) ToolBounds(id uint64, b Rect) error {
	d, e := o.edit(id)
	if e != nil {
		return e
	}
	if d.Tool == nil {
		return errors.New("missing tool dialog")
	}
	d.Tool.Bounds = b
	d.Width, d.Height = b.Width, b.Height
	o.rebuildTabs()
	return nil
}
func (o *Owner) ClientHeight() int32 { return o.clientHeight }
func (o *Owner) ToolVisible(id uint64, enabled bool) error {
	d, e := o.edit(id)
	if e != nil {
		return e
	}
	if d.Tool == nil {
		return errors.New("missing tool dialog")
	}
	if d.Tool.Hidden == enabled {
		d.Tool.Hidden = !enabled
		o.rebuildTabs()
	}
	return nil
}
func (o *Owner) ToolState(id uint64) (*ToolDialog, error) {
	d, e := o.edit(id)
	if e != nil {
		return nil, e
	}
	if d.Tool == nil {
		return nil, errors.New("missing tool dialog")
	}
	return d.Tool.clone(), nil
}
func (o *Owner) ToolColumns(id uint64, n int32) error {
	d, e := o.edit(id)
	if e != nil {
		return e
	}
	if d.Tool == nil || n <= 0 {
		return errors.New("tool columns must be positive")
	}
	d.Tool.Columns = n
	return nil
}
func (o *Owner) ToolSection(id uint64, label string) (int32, error) {
	d, e := o.edit(id)
	if e != nil {
		return -1, e
	}
	if d.Tool == nil {
		return -1, errors.New("missing tool dialog")
	}
	tab := int32(len(d.Tool.Sections))
	d.Tool.Sections = append(d.Tool.Sections, BrushSection{Node: len(d.Nodes), Columns: d.Tool.Columns})
	d.append(Node{Kind: "TabItem", Name: label, Text: label, Parent: -1})
	o.rebuildTabs()
	return tab, nil
}
func (o *Owner) ToolPage(id uint64, tab int32) error {
	d, e := o.edit(id)
	if e != nil {
		return e
	}
	if d.Tool == nil || tab < 0 || int(tab) >= len(d.Tool.Sections) {
		return errors.New("tool page outside script-created sections")
	}
	if d.Tool.Active != tab {
		d.Tool.Active = tab
		o.rebuildTabs()
	}
	return nil
}
func (o *Owner) AttachBrushes(id uint64, tab int32, callback string, lists []BrushList) error {
	d, e := o.edit(id)
	if e != nil {
		return e
	}
	if d.Tool == nil || tab < 0 || int(tab) >= len(d.Tool.Sections) {
		return errors.New("brush palette points outside script-created sections")
	}
	section := &d.Tool.Sections[tab]
	section.Lists = slices.Clone(lists)
	for i := range section.Lists {
		if section.Lists[i].Callback == "" {
			section.Lists[i].Callback = callback
		}
		section.Lists[i].Items = slices.Clone(lists[i].Items)
	}
	slices.SortStableFunc(section.Lists, func(a, b BrushList) int { return cmp.Compare(a.ID, b.ID) })
	o.rebuildTabs()
	return nil
}

func (o *Owner) AcceptBrush(in Input) (string, []int64, error) {
	current := o.view.Load()
	if !o.active || in.Frame == nil || current == nil || current.source != in.Frame.source || in.Cell == nil {
		return "", nil, errors.New("invalid tool input source")
	}
	prior, next := in.Frame.dialogs[in.Dialog], o.readDialog(in.Dialog)
	if prior == nil || next == nil || prior.Tool == nil || next.Tool == nil || prior.Tool.Hidden || next.Tool.Hidden {
		return "", nil, nil
	}
	if in.Control == -1 {
		tab := int(in.Value)
		if tab < 0 || tab >= len(prior.Tool.Sections) || tab >= len(next.Tool.Sections) {
			return "", nil, nil
		}
		return "", nil, o.ToolPage(in.Dialog, in.Value)
	}
	page := slices.IndexFunc(next.Tool.Sections, func(s BrushSection) bool { return s.Node == in.Control })
	if page < 0 || page >= len(prior.Tool.Sections) {
		return "", nil, nil
	}
	old, live := prior.Tool.Sections[page], next.Tool.Sections[page]
	list, row := int(in.Cell.Row), int(in.Cell.Ordinal)
	if list < 0 || list >= len(old.Lists) || list >= len(live.Lists) || row < 0 || row >= len(old.Lists[list].Items) || row >= len(live.Lists[list].Items) {
		return "", nil, nil
	}
	before, now := old.Lists[list], live.Lists[list]
	if old.Node != live.Node || before.ID != now.ID || before.Sticky != now.Sticky || before.Callback != now.Callback || before.Items[row] != now.Items[row] {
		return "", nil, nil
	}
	if e := o.ToolPage(in.Dialog, int32(page)); e != nil {
		return "", nil, e
	}
	if now.Sticky || !now.Items[row].Checked {
		d, err := o.edit(in.Dialog)
		if err != nil {
			return "", nil, err
		}
		section := &d.Tool.Sections[page]
		item := &section.Lists[list].Items[row]
		if now.Sticky {
			item.Checked = !item.Checked
			o.rebuildTabs()
		} else {
			if prior, ok := section.choice(); ok {
				section.Lists[prior.Row].Items[prior.Ordinal].Checked = false
			}
			item.Checked = true
			o.recordPaint(PaintTarget{Owner: in.Dialog, Index: page, tabBrush: true}, nil)
		}
	}
	return now.Callback, []int64{int64(now.ID), int64(row), int64(page)}, nil
}
