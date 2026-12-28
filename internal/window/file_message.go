//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"errors"
)

func (m *fileModal) mountFileMessage() error {
	p := m.prompt
	var owner gfc.Owner
	owner.BindStyles(p.Styles.Lookup)
	q := gfc.PopupForm{Serial: 1, Header: p.MessageTitle, HeaderAlign: 4, Content: []gfc.PopupElement{{Kind: "Body", Text: p.Message, Align: 1, Literal: true}}}
	q.AddButton(gfc.PopupButton{Text: p.Text.Confirm, Justify: 4})
	if p.ConfirmPath != "" {
		q.AddButton(gfc.PopupButton{Text: p.Text.Cancel, Justify: 4, ID: 1})
	}
	if err := owner.ReplaceForms([]gfc.PopupForm{q}); err != nil {
		return err
	}
	form := owner.Snapshot().Forms()[0]
	if form.NamedStyle.Name == "" {
		return errors.New("file message requires a window style")
	}
	s := scene{w: m.w}
	root := s.add(m.shield, "Control")
	if s.err != nil {
		return s.err
	}
	t := &DialogTree{window: m.w, root: root, formPositions: map[uint64]*formOrigin{form.Handle(): {}}}
	m.controls, t.frame = t, owner.Snapshot()
	s.tree = t
	s.set(root, "set_anchors_and_offsets_preset", 15)
	if panel := s.drawForm(root, form, form.HeaderAlign, nil, t, nil); panel != nil {
		t.menuScrolls = append(t.menuScrolls, panel)
		m.priorScroll, s.w.menuScrollOwner = s.w.menuScrollOwner, t
	}
	if s.err != nil {
		return s.err
	}
	if len(t.formSurfaces) != 1 || t.formSurfaces[0].flow == nil || len(t.formControls) != len(form.Buttons) {
		return errors.New("file message requires themed text and standard buttons")
	}
	m.keys(&s, root)
	var buttons []nodeRef
	for i, c := range t.formControls {
		path := ""
		if i == 0 {
			path = p.ConfirmPath
		}
		m.bind(&s, c.node, "pressed", false, func(string) { m.deferAction(func() { m.finish(path) }) })
		buttons = append(buttons, c.node)
	}
	s.menuFocusOrder(buttons)
	s.set(buttons[0], "grab_focus")
	if s.err != nil {
		return s.err
	}
	return m.pollFileMessage()
}

func (m *fileModal) pollFileMessage() error {
	if f := m.action; f != nil {
		m.action = nil
		f()
		return nil
	}
	s := scene{w: m.w, tree: m.controls}
	panel := m.controls.formSurfaces[0]
	if m.dirty {
		box := s.observedRect(m.shield)
		if s.err != nil || box[2] <= 0 || box[3] <= 0 {
			return s.err
		}
		panel.position.x = (int32(box[2]) - int32(panel.flow.width)) / 2
		panel.position.y = (int32(box[3]) - int32(panel.flow.height)) / 2
		panel.position.set = true
		panel.dirty = true
		m.dirty = false
	}
	if err := panel.refresh(&s); err != nil {
		return err
	}
	if err := s.refreshMenuScrolls(); err != nil {
		return err
	}
	return m.controls.refreshButtonVisuals(&s)
}
