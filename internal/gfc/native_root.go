package gfc

import (
	"errors"
	"fmt"
	"math"
)

type NativeAction struct{ invoke func(Invocation) error }

func NewNativeAction(invoke func(Invocation) error) *NativeAction {
	return &NativeAction{invoke: invoke}
}

func (a *NativeAction) Invoke(input Invocation) error {
	if a == nil || a.invoke == nil {
		return errors.New("native GFC callback is unbound")
	}
	return a.invoke(input)
}

type NativeRoot struct {
	Timed          bool
	timeActivation uint64
	Bounds         Rect
	nextInput      uint64
	nextModel      uint64
	models         []ScreenWidget
}

func (o *Owner) nativeDialog(bounds Rect, modal bool, nodes []Node) (*Dialog, error) {
	if !o.active {
		return nil, errors.New("native GFC root outside UI transaction")
	}
	d := &Dialog{Native: &NativeRoot{Bounds: bounds}, Modal: modal,
		Width: bounds.Width, Height: bounds.Height,
		controls: map[string]int{}, layouts: map[string]int{}}
	for i, n := range nodes {
		if n.Parent < -1 || n.Parent >= i {
			return nil, fmt.Errorf("native GFC parent order at %d", i)
		}
		if n.Kind == "Spacer" && n.Parent < 0 && n.SpacerExtent != 0 {
			return nil, errors.New("native root spacer needs an authored layout axis")
		}
		if n.Bounds != nil && n.Parent >= 0 {
			return nil, errors.New("absolute native placement requires the Control root, not a flow parent")
		}
		if cell := n.TreeCell; cell != nil {
			if n.Kind != "Button" || n.Bounds == nil || cell.Width < n.Bounds.Width || cell.Depth < 0 ||
				n.Bounds.Width <= 0 || n.Bounds.Height <= 0 || int64(cell.Width)+int64(n.Bounds.X) > int64(bounds.Width) {
				return nil, errors.New("invalid native tree cell")
			}
		}
		if n.NativeAction != nil && n.NativeAction.invoke == nil {
			return nil, errors.New("native GFC callback is unbound")
		}
		if n.Parent >= 0 {
			switch nodes[n.Parent].Kind {
			case "Panel", "TitledPanel", "ScrollPanel", "VBox", "HBox":
			default:
				return nil, errors.New("native GFC parent is not a container")
			}
		}

		if n.Kind == "TabItem" {
			return nil, errors.New("native Control root cannot invent a Tab owner")
		}
		if n.NativeAction != nil && (n.Action.Module != "" || n.Action.Function != "" || n.Action.Payload != "") {
			return nil, errors.New("GFC control has two callback owners")
		}
		if n.Style != "" {
			if err := o.applyNamedStyle(&n.NamedStyle, n.Style); err != nil {
				return nil, err
			}
		}
		d.append(n)
	}

	return d.clone(), nil
}

func (o *Owner) CreateNativeRoot(bounds Rect, modal bool, nodes []Node) (uint64, error) {
	d, err := o.nativeDialog(bounds, modal, nodes)
	if err != nil {
		return 0, err
	}
	return o.stageNativeRoot(d)
}

func (o *Owner) CreateConversationRoot(bounds Rect, nodes []Node) (uint64, error) {
	d, err := o.nativeDialog(bounds, false, nodes)
	if err != nil {
		return 0, err
	}
	d.TakesFocus, d.AboveInterface = true, true
	return o.stageNativeRoot(d)
}

func (o *Owner) stageNativeRoot(d *Dialog) (uint64, error) {
	if o.next == math.MaxUint64 {
		return 0, errors.New("GFC owner identity exhausted")
	}
	if err := d.validateNativeModels(); err != nil {
		return 0, err
	}
	if err := d.nativeInputIdentities(nil); err != nil {
		return 0, err
	}
	o.next++
	o.stage(o.next, d)
	o.rebuildTabs()
	return o.next, nil
}

func (o *Owner) ReplaceNativeRoot(id uint64, bounds Rect, nodes []Node) error {
	old := o.readDialog(id)
	if old == nil || old.Native == nil {
		return errors.New("native GFC root is retired")
	}
	d, err := o.nativeDialog(bounds, old.Modal, nodes)
	if err != nil {
		return err
	}
	if err := d.nativeInputIdentities(old); err != nil {
		return err
	}
	d.TakesFocus, d.AboveInterface = old.TakesFocus, old.AboveInterface
	d.Native.models = append([]ScreenWidget(nil), old.Native.models...)
	for i := range d.Native.models {
		d.Native.models[i] = cloneNativeModel(d.Native.models[i])
	}
	d.Native.nextModel = old.Native.nextModel
	d.Native.Timed, d.Native.timeActivation = old.Native.Timed, old.Native.timeActivation
	if err := d.validateNativeModels(); err != nil {
		return err
	}
	d.Disabled = old.Disabled
	d.rootHideGeneration = old.rootHideGeneration
	o.stage(id, d)
	o.rebuildTabs()
	return nil
}

func (o *Owner) RetireNativeRoot(id uint64) error {
	if !o.active {
		return errors.New("native GFC retirement outside UI transaction")
	}
	old := o.readDialog(id)
	if old == nil || old.Native == nil {
		return errors.New("native GFC root is retired")
	}
	for _, model := range old.Native.models {
		if _, err := applyPrivateModel(o.privateModels, o.activity, id, model, 2); err != nil {
			return err
		}
		if _, err := applyPrivateModel(o.privateModels, o.activity, id, model, 3); err != nil {
			return err
		}
	}
	o.stage(id, nil)
	o.rebuildTabs()
	return nil
}

func (n *NativeRoot) freshInputIdentity() (uint64, error) {
	if n.nextInput == math.MaxUint64 {
		return 0, errors.New("native input identity exhausted")
	}
	n.nextInput++
	return n.nextInput, nil
}

func (d *Dialog) nativeInputIdentities(old *Dialog) error {
	if old != nil {
		d.Native.nextInput = old.Native.nextInput
	}
	for i := range d.Nodes {
		n := &d.Nodes[i]
		if old != nil && i < len(old.Nodes) {
			p := old.Nodes[i]
			sameWidgetAction := n.WidgetAction == nil && p.WidgetAction == nil ||
				n.WidgetAction != nil && p.WidgetAction != nil && *n.WidgetAction == *p.WidgetAction
			if n.Kind == p.Kind && n.Name == p.Name && n.Parent == p.Parent &&
				n.Action == p.Action && n.NativeAction == p.NativeAction && n.Disabled == p.Disabled &&
				sameWidgetAction && n.WidgetOption == p.WidgetOption {
				n.inputGeneration = p.inputGeneration
				continue
			}
		}
		id, err := d.Native.freshInputIdentity()
		if err != nil {
			return err
		}
		n.inputGeneration = id
	}
	return nil
}

type NativePlayerLeader struct {
	Player, OtherPlayer int32
	Background          bool
}

func (d *Dialog) validateNativeModels() error {
	for i := range d.Nodes {
		node := &d.Nodes[i]
		if node.PrivateModel == nil {
			continue
		}
		found := false
		for _, model := range d.Native.models {
			if model.allocation == node.PrivateModel.allocation && model.Name == node.PrivateModel.Name && model.Kind == node.PrivateModel.Kind {
				descriptor := cloneNativeModel(model)
				node.PrivateModel = &descriptor
				found = true
				break
			}
		}
		if !found {
			return errors.New("native GFC child lost its physical private allocation")
		}
	}
	return nil
}

func (o *Owner) CreateNativePlayerLeader(id uint64, name string, bounds Rect, players NativePlayerLeader) (ScreenWidget, error) {
	var model ScreenWidget
	if !o.active {
		return model, errors.New("native model outside GFC transaction")
	}
	old := o.readDialog(id)
	if old == nil || old.Native == nil {
		return model, errors.New("native model has no Control root")
	}
	if old.Native.nextModel == math.MaxUint64 {
		return model, errors.New("native model identity exhausted")
	}
	d := old.clone()
	d.Native.nextModel++
	model = ScreenWidget{Kind: "Leaderhead", Name: name, Rect: bounds, NativeLeader: &players, allocation: d.Native.nextModel, incarnation: d.Native.nextModel}
	applied, err := applyPrivateModel(o.privateModels, o.activity, id, model, 0)
	if err != nil {
		return model, err
	}
	if !applied {
		return model, errors.New("native player leader requires the shared SDK constructor")
	}
	model.sdkPrivateScene = true
	if _, err = applyPrivateModel(o.privateModels, o.activity, id, model, 4); err != nil {
		return model, err
	}
	d.Native.models = append(d.Native.models, cloneNativeModel(model))
	o.stage(id, d)
	o.rebuildTabs()
	return model, nil
}

func (o *Owner) NativeLeaderCommand(id uint64, model ScreenWidget, command LeaderCommand, value int32) error {
	if !o.active {
		return errors.New("native leader command outside GFC transaction")
	}
	d := o.readDialog(id)
	if d == nil || d.Native == nil {
		return errors.New("native leader root is retired")
	}
	var canonical ScreenWidget
	present := false
	for _, w := range d.Native.models {
		if w.allocation == model.allocation && w.Name == model.Name {
			canonical = cloneNativeModel(w)
			present = true
			break
		}
	}
	m := o.privateModels
	if !present || !canonical.sdkPrivateScene || m == nil || m.Leader == nil {
		return errors.New("native leader command lost its physical owner")
	}
	if m.failure != nil {
		return m.failure
	}
	if err := m.Leader(m.frame, id, canonical, command, value); err != nil {
		m.failure = err
		return o.activity.reject(err)
	}
	m.changed = true
	return nil
}

func (o *Owner) ClientSize() (int32, int32) { return o.clientWidth, o.clientHeight }

func cloneNativeModel(model ScreenWidget) ScreenWidget {
	if model.NativeLeader != nil {
		pair := *model.NativeLeader
		model.NativeLeader = &pair
	}
	return model
}

func (o *Owner) nativeHoverTarget(input *Input) (*ScreenEvent, bool) {
	if input == nil || input.Frame == nil {
		return nil, false
	}
	current := o.Snapshot()
	if current == nil || !current.SameOwner(input.Frame) {
		return nil, false
	}
	old, next := input.Frame.dialogs[input.Dialog], current.dialogs[input.Dialog]
	if old == nil || next == nil || old.Native == nil || next.Native == nil || !old.enabled() || !next.enabled() || old.rootHideGeneration != next.rootHideGeneration {
		return nil, false
	}
	i := input.Control
	if i < 0 || i >= len(old.Nodes) || i >= len(next.Nodes) {
		return nil, false
	}
	shown, live := old.Nodes[i], next.Nodes[i]
	if shown.WidgetAction == nil || live.WidgetAction == nil || *shown.WidgetAction != *live.WidgetAction || shown.WidgetOption != live.WidgetOption || shown.inputGeneration != live.inputGeneration {
		return nil, false
	}
	for at := i; at >= 0; at = old.Nodes[at].Parent {
		if at >= len(next.Nodes) {
			return nil, false
		}
		a, b := old.Nodes[at], next.Nodes[at]
		if a.Kind != b.Kind || a.Name != b.Name || a.Parent != b.Parent {
			return nil, false
		}
	}
	return &ScreenEvent{ID: -1, Name: live.Name, Action: *live.WidgetAction, Option: live.WidgetOption, handle: input.Dialog}, true
}

func (o *Owner) SetNativeRootTimed(id uint64, enabled bool) error {
	if !o.active {
		return errors.New("native time activation outside GFC transaction")
	}
	old := o.readDialog(id)
	if old == nil || old.Native == nil {
		return errors.New("native time root is retired")
	}
	if old.Native.Timed == enabled {
		return nil
	}
	d := old.clone()
	if enabled {
		if d.Native.timeActivation == math.MaxUint64 {
			return errors.New("native time activation exhausted")
		}
		d.Native.timeActivation++
	}
	d.Native.Timed = enabled
	o.stage(id, d)
	o.rebuildTabs()
	return nil
}

func (o *Owner) NativeRootTime(t ScreenTick, id uint64) (float32, bool) {
	f := o.Snapshot()
	if f == nil || t.source != f.source {
		return 0, false
	}
	d := o.readDialog(id)
	if d == nil || d.Native == nil || !d.Native.Timed || !d.enabled() {
		return 0, false
	}
	dt, ok := t.intervals[id]
	if !ok || dt.activation != d.Native.timeActivation || dt.elapsed <= 0 {
		return 0, false
	}
	return float32(dt.elapsed.Seconds()), true
}

func (o *Owner) AdvanceNativePrivateModels(id uint64, seconds float32) error {
	if !o.active {
		return errors.New("native TIME outside GFC transaction")
	}
	d := o.readDialog(id)
	if d == nil || d.Native == nil {
		return errors.New("native TIME root is retired")
	}
	m := o.privateModels
	if m == nil {
		return errors.New("native TIME receiver is unbound")
	}
	if m.failure != nil {
		return m.failure
	}
	if err := m.Advance(m.frame, id, seconds); err != nil {
		m.failure = err
		return o.activity.reject(err)
	}
	m.changed = true
	return nil
}

func (o *Owner) NativeNodePresent(id uint64, name string) bool {
	d := o.readDialog(id)
	if d == nil || d.Native == nil {
		return false
	}
	for _, node := range d.Nodes {
		if node.Name == name {
			return true
		}
	}
	return false
}
