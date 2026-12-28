package gfc

type View struct {
	dialog     uint64
	page       int
	generation *Frame
}
type Page struct {
	Dialog   uint64
	Revision uint64
	Title    string
	Tabs     []Node
	Selected int

	Controls []int
}

func (v *View) Present(frame *Frame, id uint64) (Page, bool) {
	if frame == nil || frame.dialogs[id] == nil {
		v.generation = nil
		v.dialog = 0
		v.page = 0
		return Page{}, false
	}
	if !frame.dialogs[id].enabled() {
		v.generation = nil
		return Page{}, false
	}
	if v.dialog != id || !frame.SameOwner(v.generation) || v.generation.dialogs[id].PageRevision != frame.dialogs[id].PageRevision {
		v.page = int(frame.dialogs[id].ActiveTab)
	}
	v.dialog = id
	v.generation = frame
	d := frame.dialogs[id]
	p := Page{Dialog: id, Revision: frame.Revision(), Title: d.Title}
	visible := make([]bool, len(d.Nodes))
	for i, n := range d.Nodes {
		if n.Kind == "TabItem" {
			visible[i] = len(p.Tabs) == v.page

			p.Tabs = append(p.Tabs, Node{Kind: n.Kind, Name: n.Name, Text: n.Text, Parent: -1})
		} else if n.Parent >= 0 && visible[n.Parent] {
			visible[i] = true
			p.Controls = append(p.Controls, i)
		}
	}
	p.Selected = v.page
	return p, true
}

func (v *View) Select(painted Page, tab int) bool {
	if v.generation == nil || painted.Revision != v.generation.Revision() || painted.Dialog != v.dialog || painted.Selected != v.page || tab < 0 {
		return false
	}
	d := v.generation.dialogs[v.dialog]
	n := 0
	for _, node := range d.Nodes {
		if node.Kind == "TabItem" {
			n++
		}
	}
	if tab >= n {
		return false
	}
	v.page = tab
	return true
}
