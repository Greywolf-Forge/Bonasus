package gfc

import "errors"

func (s *Screen) activityRoot() ActivityDescriptor {
	return ActivityDescriptor{Ref: ActivityRef{Screen: s.handle}, Class: ActivityScreenRoot,
		Flags: 0xc0, Shown: !s.RootHidden, ScreenActive: s.Active, Activation: s.activation}
}
func (s *Screen) activityRef(w ScreenWidget) ActivityRef {
	return ActivityRef{Screen: s.handle, Allocation: w.allocation}
}
func (s *Screen) activityParent(name string) ActivityRef {
	if i, ok := s.named[name]; ok {
		return s.activityRef(s.Widgets[i])
	}
	return ActivityRef{Screen: s.handle}
}
func (s *Screen) activityDescriptor(w ScreenWidget) ActivityDescriptor {
	d := ActivityDescriptor{Ref: s.activityRef(w), Parent: s.activityParent(w.Parent),
		Activation: s.activation, Shown: !w.Hidden, Disabled: w.Disabled, HitTest: w.HitTest}
	switch {
	case w.Kind == "Table" && w.Table != nil:
		d.Class = ActivityTable
		if w.Table.Simple {
			d.Class = ActivitySimpleTable
		}
	case w.Kind == "TextList" && w.List != nil:
		d.Class = ActivityTextList
	}
	if d.Class != ActivityUnresolved {

		d.Flags = 0x20
	}
	return d
}

const (
	ActivityOrderFront uint8 = iota
	ActivityOrderBack
	ActivityOrderForward
	ActivityOrderBackward
)

func (s *Screen) activityOrder(w ScreenWidget, reason uint8) error {
	return s.activity.append(ActivityOp{Kind: ActivitySiblingOrder, Target: s.activityRef(w),
		Parent: s.activityParent(w.Parent), Reason: reason})
}

func (s *Screen) activityTarget(name string) (ActivityRef, int, bool) {
	if i, ok := s.named[name]; ok {
		return s.activityRef(s.Widgets[i]), i, true
	}
	if name == "Background" {
		return ActivityRef{Screen: s.handle}, -1, true
	}
	return ActivityRef{}, 0, false
}
func activityPolicy(value int32) uint32 {
	switch value {
	case 1:
		return 0x40
	case 2:
		return 0x10
	case 3:
		return 0x20
	}
	return 0
}

func (s *Screen) updateRootActivity(method string, args []any) bool {
	if s.activity == nil {
		return false
	}
	op := ActivityOp{Target: ActivityRef{Screen: s.handle}}
	switch method {
	case "setFocus":
		op.Kind = ActivityFocusRequest
	case "setActivation":
		op.Kind, op.Flags = ActivityPolicyWrite, activityPolicy(args[1].(int32))
	case "enable":
		op.Kind, op.Value = ActivityDisabledWrite, !args[1].(bool)
	case "setHitTest":
		op.Kind, op.Flags = ActivityHitTestWrite, uint32(args[1].(int32))
	default:
		return false
	}
	_ = s.activity.append(op)
	return false
}

var ErrActivityConditionalShown = errors.New("GFC activity hideList needs the live Shown condition before local visibility publication")
