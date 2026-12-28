package gfc

import (
	"fmt"
	"slices"
)

func (s *Screen) within(name, ancestor string) bool {
	for name != "" {
		if name == ancestor {
			return true
		}
		pos, ok := s.named[name]
		if !ok {
			return false
		}
		parent := s.Widgets[pos].Parent
		if parent == name {
			return false
		}
		name = parent
	}
	return false
}

func (s *Screen) splitBranch(pos int) (rest, branch []ScreenWidget) {
	name := s.Widgets[pos].Name
	rest = make([]ScreenWidget, 0, len(s.Widgets))
	for i, w := range s.Widgets {
		if i == pos || s.within(w.Parent, name) {
			branch = append(branch, w)
		} else {
			rest = append(rest, w)
		}
	}
	return
}

func (s *Screen) moveBranch(pos int, front bool) bool {
	w := &s.Widgets[pos]
	reason := ActivityOrderBack
	if front {
		reason = ActivityOrderFront
	}
	start := 0
	if !front {
		if parent, ok := s.named[w.Parent]; ok {
			start = parent + 1
		}
	}
	end := pos + 1
	for end < len(s.Widgets) && s.within(s.Widgets[end].Parent, w.Name) {
		end++
	}
	for i := end + 1; i < len(s.Widgets); i++ {
		if !s.within(s.Widgets[i].Parent, w.Name) {
			continue
		}
		rest, branch := s.splitBranch(pos)
		if front {
			start = len(rest)
		}
		if err := s.activityOrder(*w, reason); err != nil {
			return false
		}
		s.Widgets = slices.Insert(rest, start, branch...)
		s.indexWidgets()
		return true
	}
	length := end - pos
	if front {
		start = len(s.Widgets) - length
	}
	if pos == start {
		return false
	}
	if err := s.activityOrder(*w, reason); err != nil {
		return false
	}
	var one [1]ScreenWidget
	var branch []ScreenWidget
	if length == 1 {
		one[0] = *w
		branch = one[:]
	} else {
		branch = slices.Clone(s.Widgets[pos:end])
	}
	first, last := min(start, pos), max(start, pos)+length
	if front {
		copy(s.Widgets[pos:start], s.Widgets[end:])
	} else {
		copy(s.Widgets[start+length:end], s.Widgets[start:pos])
	}
	copy(s.Widgets[start:start+length], branch)
	for i := first; i < last; i++ {
		if name := s.Widgets[i].Name; name != "" {
			s.named[name] = i
		}
	}
	return true
}

func (s *Screen) siblingParent(widget ScreenWidget) string {
	if widget.Parent == "Background" {
		if _, exists := s.named["Background"]; !exists {
			return ""
		}
	}
	return widget.Parent
}

func (s *Screen) stepSibling(pos int, forward bool) (bool, error) {
	w := s.Widgets[pos]
	parent := s.siblingParent
	dir := -1
	if forward {
		dir = 1
	}
	for peer := pos + dir; peer >= 0 && peer < len(s.Widgets); peer += dir {
		other := s.Widgets[peer]
		if parent(w) != parent(other) {
			continue
		}
		if parent(w) != "" || !w.ordinaryRootBand || !other.ordinaryRootBand {
			return false, fmt.Errorf("unresolved GFC sibling order flags for %s (%s) and %s (%s)", w.Name, w.Kind, other.Name, other.Kind)
		}
		reason := ActivityOrderBackward
		if forward {
			reason = ActivityOrderForward
		}
		if err := s.activityOrder(w, reason); err != nil {
			return false, err
		}
		rest, branch := s.splitBranch(pos)
		slot := slices.IndexFunc(rest, func(item ScreenWidget) bool { return item.allocation == other.allocation })
		if forward {
			slot++
		}
		s.Widgets = slices.Insert(rest, slot, branch...)
		s.indexWidgets()
		return true, nil
	}
	return false, nil
}

func (s *Screen) indexWidgets() {
	clear(s.named)
	for i, w := range s.Widgets {
		if w.Name != "" {
			s.named[w.Name] = i
		}
	}
}

func (s *Screen) removeBranch(pos int) {
	retired, err := s.privateModelDetachBranch(pos)
	if err != nil {
		return
	}
	if err := s.activity.append(ActivityOp{Kind: ActivityRetireBranch, Target: s.activityRef(s.Widgets[pos])}); err != nil {
		return
	}
	name := s.Widgets[pos].Name
	if s.Widgets[pos].Kind == "ReplayMap" {
		s.Minimap = Minimap{Override: s.Minimap.Override}
	}
	s.unlinkTableChild(s.Widgets[pos])
	if s.within(s.Focus, name) {
		s.Focus = ""
	}

	dead := make(map[string]bool)
	if name != "" {
		dead[name] = true
		delete(s.named, name)
	}
	write := pos
	for i := pos + 1; i < len(s.Widgets); i++ {
		w := &s.Widgets[i]
		if dead[w.Parent] {
			if w.Name != "" {
				dead[w.Name] = true
				delete(s.named, w.Name)
			}
			continue
		}
		if w.Name != "" {
			s.named[w.Name] = write
		}
		s.Widgets[write] = *w
		write++
	}
	clear(s.Widgets[write:])
	s.Widgets = s.Widgets[:write]
	for _, w := range retired {
		if err := s.privateModelCall(w, 3); err != nil {
			return
		}
	}
}

func (s *Screen) updateControl(method, name string, args []any) bool {
	if method == "setViewMin" {

		name += "_FXS_ScrollPanel_Magic_Ext"
	}
	_, pos, found := s.activityTarget(name)
	if !found {
		return false
	}
	if pos < 0 {
		return s.updateRootActivity(method, args)
	}
	w := &s.Widgets[pos]
	switch method {
	case "setState":
		value := args[1].(bool)
		if w.Kind != "ArtCheck" || w.Checked == value {
			return false
		}
		w.Checked = value
	case "enable":
		disabled := !args[1].(bool)
		if err := s.activity.append(ActivityOp{Kind: ActivityDisabledWrite, Target: s.activityRef(*w), Value: disabled}); err != nil {
			return false
		}
		if w.Disabled == disabled {
			return false
		}
		w.Disabled = disabled
		s.serial++
		w.incarnation = s.serial
	case "setHitTest":
		value := args[1].(int32)
		if err := s.activity.append(ActivityOp{Kind: ActivityHitTestWrite, Target: s.activityRef(*w), Flags: uint32(value)}); err != nil {
			return false
		}
		if w.HitTest == value {
			return false
		}
		w.HitTest = value
		s.serial++
		w.incarnation = s.serial
	case "changeImageButton", "changeDDSGFC":
		value := args[1].(string)
		if w.Art == value {
			return false
		}
		w.Art = value
	case "setActivation":

		flags := uint8(activityPolicy(args[1].(int32)))
		if err := s.activity.append(ActivityOp{Kind: ActivityPolicyWrite, Target: s.activityRef(*w), Flags: uint32(flags)}); err != nil {
			return false
		}
		if w.ActivationFlags == flags {
			return false
		}
		w.ActivationFlags = flags
	case "setPanelColor":
		if w.Kind != "Panel" && w.Kind != "ScrollPanel" {
			return false
		}
		rgb := [3]int32{args[1].(int32), args[2].(int32), args[3].(int32)}
		if w.HasPanelRGB && w.PanelRGB == rgb {
			return false
		}
		w.PanelRGB, w.HasPanelRGB = rgb, true
	case "setViewMin":
		if w.Kind != "ScrollPanel" {
			return false
		}
		prev := w.ViewMin
		for axis := range prev {
			if v := args[axis+1].(int32); v >= 0 {
				w.ViewMin[axis] = v
			}
		}
		return prev != w.ViewMin
	case "setFocus":
		if err := s.activity.append(ActivityOp{Kind: ActivityFocusRequest, Target: s.activityRef(*w), Reason: 0}); err != nil {
			return false
		}
		if s.Focus == name {
			return false
		}
		s.Focus = name
	case "moveToFront", "moveToBack":
		return s.moveBranch(pos, method == "moveToFront")
	}
	return true
}
