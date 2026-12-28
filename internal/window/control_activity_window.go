//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/processinput"
	"errors"
	"fmt"
	"slices"
	"unsafe"
)

func (w *Window) UseControlActivity(owner *gfc.Owner, process *processinput.Owner, authoredBytes, localBytes uint64) error {
	if e := w.check(); e != nil {
		return e
	}
	if owner == nil || process == nil || w.gui != nil || w.screenRootFrame != nil || w.activity != nil || w.nativeCallDepth != 0 {
		return errActivityProfile
	}
	if localBytes < uint64(unsafe.Sizeof(gfc.ActivityOp{})) {
		return gfc.ErrActivityCapacity
	}
	m, e := w.controlMessageRuntime()
	if e != nil {
		return e
	}
	for _, name := range []string{doActivateName, onActivateName, doSetFocusName, onKeyFocusName} {
		if _, e := m.properties.RegisterVoid(name); e != nil {
			return e
		}
	}
	if e := gfc.RegisterControlFlagDeclarations(&m.properties); e != nil {
		return e
	}
	if e := owner.ConfigureActivity(authoredBytes); e != nil {
		return e
	}
	w.activity = &windowActivity{window: w, snapshot: owner.Snapshot, process: process, localBytes: localBytes, nodes: map[activityRef]*activityControl{}}
	return nil
}

type activityDraft struct {
	ops    []gfc.ActivityOp
	styles map[activityRef]theme.Style
}

func (a *windowActivity) prepare(f *gfc.Frame) (*activityDraft, error) {
	if a == nil {
		return nil, nil
	}
	if !f.SameOwner(a.snapshot()) || f.ActivitySequence() < a.accepted.ActivitySequence() {
		return nil, gfc.ErrActivityRange
	}
	if len(f.Forms()) != 0 || len(f.MountedDialogIDs()) != 0 || a.window.nativeMessages.filters.Len() != 0 {
		return nil, errActivityProfile
	}
	count := f.ActivitySequence() - a.accepted.ActivitySequence()
	if a.tail.last != nil && f.ActivitySequence() < a.tail.last.after {
		return nil, gfc.ErrActivityRange
	}
	controls := uint64(len(a.nodes))
	if controls == 0 {
		controls++
	}
	if !a.admitsActivity(count, controls, a.tail.count, a.tail.first != nil) {
		return nil, gfc.ErrActivityCapacity
	}
	d := &activityDraft{ops: make([]gfc.ActivityOp, 0, count), styles: make(map[activityRef]theme.Style)}
	known := make(map[activityRef]bool)
	for ref := range a.nodes {
		if ref.Screen != 0 {
			known[ref] = true
		}
	}
	e := f.ActivitySince(a.accepted, func(seq uint64, op gfc.ActivityOp) error {
		node := op.Node
		if a.tail.last != nil && op.Kind != gfc.ActivityFocusRequest {
			return errActivityProfile
		}
		if op.Kind == gfc.ActivityAttach || op.Kind == gfc.ActivityRootCreate {
			controls++
			if !a.admitsActivity(count, controls, a.tail.count, a.tail.first != nil) {
				return gfc.ErrActivityCapacity
			}
		}
		switch op.Kind {
		case gfc.ActivityRootCreate:
			if node.Class != gfc.ActivityScreenRoot || node.Ref.Screen == 0 || node.Ref.Allocation != 0 || node.Flags != 0xc0 || known[node.Ref] || !node.Shown {
				return errActivityProfile
			}
			known[node.Ref] = false
		case gfc.ActivityScreenShow:
			shown, ok := known[op.Target]
			if !ok || shown || op.Target.Allocation != 0 || !node.ScreenActive || !node.Shown {
				return errActivityProfile
			}
			known[op.Target] = true
		case gfc.ActivityAttach:
			if (node.Class != gfc.ActivityTable && node.Class != gfc.ActivityTextList) || node.Ref.Allocation == 0 || node.Parent != (activityRef{Screen: node.Ref.Screen}) || !known[node.Parent] || !node.Shown || node.Disabled || node.Flags != 0x20 || known[node.Ref] {
				return fmt.Errorf("attach %+v at %d: %w", node, seq, errActivityProfile)
			}
			known[node.Ref] = true
		case gfc.ActivityRetireBranch:

			n := a.nodes[op.Target]
			if len(d.ops) != 0 || n == nil || op.Target.Allocation == 0 || n.holds != 0 || n == a.keyboard || n.words.Primary&0xf0 != 0x20 || n.words.Dynamic&0x02000000 != 0 || len(n.receiver.backing.children) != 0 || n.parent() == nil || n.parent().child == (focusTarget{Ref: op.Target, Present: true}) {
				return errActivityProfile
			}
			delete(known, op.Target)
		case gfc.ActivityPolicyWrite:
			if !known[op.Target] || op.Target.Allocation == 0 || op.Flags != 0 && op.Flags != 0x20 {
				return errActivityProfile
			}
		case gfc.ActivityFocusRequest:
			if !known[op.Target] || op.Reason != 0 {
				return errActivityProfile
			}
		default:
			return fmt.Errorf("activity kind %d at %d: %w", op.Kind, seq, errActivityProfile)
		}
		d.ops = append(d.ops, op)
		return nil
	})
	if e != nil {
		return nil, e
	}
	for _, screen := range f.Screens() {
		root := activityRef{Screen: screen.Handle()}
		if !screen.Active || screen.RootHidden || !known[root] {
			return nil, errActivityProfile
		}
		delete(known, root)
		for _, widget := range screen.Widgets {
			ref := activityRef{Screen: screen.Handle(), Allocation: widget.Allocation()}
			if !known[ref] || widget.AutoPlaced || widget.Disabled || widget.Hidden || widget.NamedStyle.Name == "" {
				return nil, errActivityProfile
			}
			if widget.Table != nil {
				for _, cell := range widget.Table.Cells {
					if (cell.Kind != gfc.TableText && cell.Kind != gfc.TableInt) || cell.Control != 0 {
						return nil, errActivityProfile
					}
				}
			}
			if n := a.nodes[ref]; n != nil && n.style != widget.NamedStyle {
				return nil, errActivityProfile
			}
			d.styles[ref] = widget.NamedStyle
			delete(known, ref)
		}
	}
	if len(known) != 0 {
		return nil, errActivityProfile
	}
	return d, nil
}

func (a *windowActivity) create(ref, parent activityRef, node nodeRef, style theme.Style, class gfc.ActivityClass) error {

	var initial uint32
	if ref.Allocation == 0 {
		initial = 0x040010c0
	}
	if e := a.attach(ref, parent, class, gfc.ControlFocusWords{Primary: initial, Dynamic: 0x80000000}, node); e != nil {
		return e
	}
	n := a.nodes[ref]
	n.request.Primary = initial
	n.style = style
	req := n.request
	switch {
	case ref.Screen == 0:
		req.Primary = req.Primary&^0x3000 | 0x4000
		if e := n.negotiate(req, 0); e != nil {
			return e
		}
		req.Primary &^= 0xf0
	case ref.Allocation == 0:
		req.Primary = req.Primary&^0x5000 | 0x2000
	default:
		req.Primary = req.Primary&^0xd0 | 0x20
	}
	if e := n.negotiate(req, 0); e != nil {
		return e
	}
	return nil
}

func (a *windowActivity) show(ref activityRef) error {
	n, e := a.lookup(ref)
	if e != nil {
		return e
	}
	if n.words.Primary&1 == 0 {
		if parent := n.parent(); parent == nil || parent.words.Dynamic&0x01000000 != 0 {
			n.words.Dynamic |= 0x01000000
		}
	}
	return nil
}

func (a *windowActivity) focus(ref activityRef, reason uint32) error {
	result, e := gfc.RequestControlFocus(a, ref, reason)
	if e != nil {
		return e
	}
	if !result.Completed {
		return errDialogTreeRetired
	}
	return nil
}

func (a *windowActivity) present(t *DialogTree, d *activityDraft) error {
	if !t.current() {
		return errDialogTreeRetired
	}
	w := a.window
	if len(a.nodes) == 0 {
		if e := a.create(activityRef{}, activityRef{}, w.guiRoot, theme.Style{}, gfc.ActivityUnresolved); e != nil {
			return e
		}
		if e := a.show(activityRef{}); e != nil {
			return e
		}
	} else {
		if len(d.ops) > 0 && d.ops[0].Kind == gfc.ActivityRetireBranch {
			ref := d.ops[0].Target
			n := a.nodes[ref]
			p := n.receiver.backing.parent
			i := slices.Index(p.children, n.receiver.backing)
			if i < 0 {
				return errActivityProfile
			}
			p.children = slices.Delete(p.children, i, i+1)
			delete(a.nodes, ref)
			if e := n.receiver.retire(); e != nil {
				return e
			}
			d.ops = d.ops[1:]
		}

		s := scene{w: w}
		for ref, n := range a.nodes {
			if ref.Allocation != 0 {
				node := t.activityTargets[ref]
				if node == nil {
					return errDialogTreeRetired
				}
				n.receiver.backing.id = uint64(s.integer(node, "get_instance_id"))
				if s.err != nil {
					return s.err
				}
			}
			if _, e := a.lookup(ref); e != nil {
				return e
			}
		}
	}
	if e := a.restoreCheckpoint(); e != nil {
		return e
	}
	local := a.tail.first
	for i, op := range d.ops {
		var e error
		switch op.Kind {
		case gfc.ActivityRootCreate:
			ref := op.Node.Ref
			e = a.create(ref, activityRef{}, w.screenRoots[ref.Screen].node, theme.Style{}, op.Node.Class)
		case gfc.ActivityScreenShow:
			if e = a.show(op.Target); e == nil {
				e = a.focus(op.Target, 0)
			}
		case gfc.ActivityAttach:
			ref := op.Node.Ref
			if e = a.create(ref, op.Node.Parent, t.activityTargets[ref], d.styles[ref], op.Node.Class); e == nil {
				a.nodes[ref].activation = op.Node.Activation
				e = a.show(ref)
			}
		case gfc.ActivityPolicyWrite:
			n := a.nodes[op.Target]
			req := n.request
			req.Primary = req.Primary&^0xf0 | op.Flags
			e = n.negotiate(req, 0)
		case gfc.ActivityFocusRequest:
			e = a.focus(op.Target, uint32(op.Reason))
		default:
			return errActivityProfile
		}
		if e != nil {
			return fmt.Errorf("activity op %d %v: %w", op.Kind, op.Target, e)
		}
		for local != nil && local.after == a.accepted.ActivitySequence()+uint64(i)+1 {
			n := a.nodes[local.ref]
			if n == nil || n.activation != local.activation {
				return gfc.ErrActivityRange
			}
			if e = a.focus(local.ref, 1); e != nil {
				return e
			}
			local = local.next
		}
	}
	if local != nil {
		return gfc.ErrActivityRange
	}
	return a.paint(t)
}
func (a *windowActivity) paint(t *DialogTree) error {
	for ref := range t.activityTargets {
		state, e := a.ReadActivation(ref)
		if e != nil {
			return e
		}
		activity := theme.TableInactive
		if state.Active {
			activity = theme.TableActive
		}
		if e = t.paintTableActivity(ref, activity); e != nil {
			return e
		}
	}
	return nil
}

func (a *windowActivity) pointer(t *DialogTree, object nodeRef) error {
	target, ok := t.buttonTargets[object]
	if !ok || !target.input.IsScreen() {
		return nil
	}
	in := target.input
	screen, activation, allocation := in.HoverIdentity()
	ref := activityRef{Screen: screen, Allocation: allocation}
	if t.activityTargets[ref] == nil {
		return nil
	}
	current := a.snapshot()
	hit := in
	hit.Frame = current
	if !current.SameOwner(a.accepted) || a.nodes[ref] == nil || a.nodes[ref].activation != activation || !in.SameButton(hit) || !hit.ScreenHitTestable() {
		return gfc.ErrActivityRange
	}
	if e := a.fence(current, ref, activation); e != nil {
		return e
	}
	var e error
	drain := a.window.withNativeCall(func() {
		if e = a.focus(ref, 1); e == nil {
			e = a.paint(t)
		}
	})
	return errors.Join(e, drain)
}
