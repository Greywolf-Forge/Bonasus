//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"fmt"
	"math"
	"runtime/cgo"
)

type formPullDownKey struct {
	handle, serial uint64
	group          int32
	ordinal        int
}
type formPullDownState struct {
	source, value *gfc.PullDown
}

type formPullDownGroups map[int32][]*formPullDownState

func cloneFormPullDowns(old formPullDownGroups, content []gfc.PopupElement) formPullDownGroups {
	groups := make(formPullDownGroups)
	for _, part := range content {
		if part.Kind != "PullDown" || part.PullDown == nil {
			continue
		}
		ordinal := len(groups[part.Group])
		value := part.PullDown
		if prior := old[part.Group]; ordinal < len(prior) && prior[ordinal].source.Equal(part.PullDown) {
			value = prior[ordinal].value
		}
		state := &formPullDownState{source: part.PullDown.Clone(), value: value.Clone()}
		groups[part.Group] = append(groups[part.Group], state)
	}
	return groups
}
func formPullDownValues(groups formPullDownGroups) map[int32]int32 {
	if len(groups) == 0 {
		return nil
	}
	values := make(map[int32]int32, len(groups))
	for group, controls := range groups {
		values[group] = controls[len(controls)-1].value.ReturnValue()
	}
	return values
}

type formPullDownMeasure struct {
	style                        theme.Style
	width, height, minimumHeight int32
	button                       [2]int32
}

func (s *scene) measureFormPullDown(q gfc.PopupForm, part gfc.PopupElement) (out formPullDownMeasure, err error) {
	style, err := q.NamedStyle.StandardCombo()
	if err != nil {
		return out, err
	}
	return s.measureCombo(style, part.PullDown)
}

func (s *scene) measureCombo(style theme.Style, items *gfc.PullDown) (out formPullDownMeasure, err error) {
	if items == nil {
		return out, fmt.Errorf("Combo has no item owner")
	}
	out.style = style
	defaultHeight, err := out.style.ComboHeight()
	if err != nil {
		return out, err
	}
	_, arrowWidth, arrowHeight, _, err := out.style.ComboButton()
	if err != nil {
		return out, err
	}
	metrics, err := out.style.ComboTextMetrics()
	if err != nil {
		return out, err
	}
	var width, height int64
	for _, item := range items.Items {
		var itemWidth, itemHeight int64
		if item.Text != "" {
			for i, face := range metrics.Fonts {
				if i == 1 && face == metrics.Fonts[0] {
					continue
				}
				m, e := s.w.measureFileField(face, item.Text, "")
				if e != nil {
					return out, e
				}
				itemWidth = max(itemWidth, int64(m.path))
				itemHeight = max(itemHeight, int64(m.Height))
			}
			itemWidth = max(itemWidth+int64(metrics.TextMargin[0])+int64(metrics.TextMargin[2]), int64(metrics.Minimum))
		}
		itemHeight += int64(metrics.TextMargin[1]) + int64(metrics.TextMargin[3])
		itemWidth += int64(metrics.ContentMargin[0]) + int64(metrics.ContentMargin[2])
		itemHeight += int64(metrics.ContentMargin[1]) + int64(metrics.ContentMargin[3])
		width, height = max(width, itemWidth), max(height, itemHeight)
	}
	itemHeight := height
	width += int64(arrowWidth)
	height = max(height, int64(defaultHeight), int64(arrowHeight))
	if width < 0 || height <= 0 || width > math.MaxInt32 || height > math.MaxInt32 {
		return out, fmt.Errorf("invalid popup Combo preferred size")
	}
	out.button = [2]int32{arrowWidth, arrowHeight}
	out.width, out.height, out.minimumHeight = int32(width), int32(height), int32(itemHeight)
	return out, nil
}

func (s *scene) drawFormPullDown(parent nodeRef, t *DialogTree, q gfc.PopupForm, part gfc.PopupElement, m formPullDownMeasure, width int32, ordinal int) {
	state := t.pulls[q.Handle()][part.Group][ordinal]
	root := s.add(parent, "Button")
	s.set(root, "set_custom_minimum_size", vec2{float32(m.width), float32(m.height)})
	s.set(root, "set_h_size_flags", 3)
	s.set(root, "set_v_size_flags", 4)
	selected := ""
	if state.value.Selected >= 0 && int64(state.value.Selected) < int64(len(state.value.Items)) {
		selected = state.value.Items[state.value.Selected].Text
	}
	b := &pullDownButton{node: root, form: t, formKey: formPullDownKey{q.Handle(), q.Serial, part.Group, ordinal}, data: state.value, style: m.style, enabled: true}
	t.formPullDowns[b.formKey] = b
	s.mountPullDownFace(b, gfc.Rect{Width: width, Height: m.height}, false)
	s.set(root, "set_accessibility_name", selected)
	if part.Help != "" {
		s.tree.staticTips.bindControlHelp(s, root, q.NamedStyle, part.Help)
	}
	t.trackForm(root, q, "PullDown", "", part.Group)
	t.formControls[len(t.formControls)-1].comboOrdinal = ordinal

	s.listenFormFocus(t, q, root, "PullDown")
	if s.err != nil || t.signal == 0 {
		return
	}
	h := cgo.NewHandle(func(string) {
		if err := s.w.openPullDown(b); err != nil {
			t.inputError = err
		}
	})
	t.textSignals = append(t.textSignals, h)
	s.listenText(root, "pressed", false, h)
}
