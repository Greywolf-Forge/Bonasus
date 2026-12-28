//go:build libgodot && linux && amd64 && cgo

package window

import "bonasusx5/internal/gfc"

type screenLayer struct {
	content      nodeRef
	id           uint64
	lastAuthored int
	mounted      []nodeRef
}

type screenSlots struct{ physical, logical []int }

func (t *DialogTree) physicalSlot(id uint64, current int) int {
	if slots, ok := t.slotOrders[id]; ok {
		return slots.physical[current]
	}
	return current
}
func (t *DialogTree) logicalSlot(id uint64, mounted int) int {
	if slots, ok := t.slotOrders[id]; ok {
		return slots.logical[mounted]
	}
	return mounted
}

func (t *DialogTree) moveRootLabels(frame *gfc.Frame) (bool, error) {
	change := frame.LabelOrderSince(t.frame)
	if change == nil {
		return false, nil
	}
	id, count := change.Screen, len(change.Previous)
	layer, ok := t.screenLayers[id]
	if !ok || layer.lastAuthored < 0 || len(layer.mounted) != count {
		return false, nil
	}
	slots := t.composeSlots(id, change.Previous)
	nodes := make([]nodeRef, len(change.Labels))
	for i := range nodes {
		nodes[i] = t.labels[gfc.PaintTarget{Owner: id, Index: slots.physical[count-len(nodes)+i]}]
		if nodes[i] == nil || layer.mounted[slots.physical[count-len(nodes)+i]] == nil {
			return false, nil
		}
	}
	s := scene{w: t.window, tree: t}
	for i, node := range nodes {
		w := change.Labels[i]
		s.refreshScreenLabel(node, w)
		slot := slots.physical[count-len(nodes)+i]
		s.set(layer.content, "move_child", layer.mounted[slot], layer.lastAuthored)
	}
	if s.err != nil {
		return false, s.err
	}
	t.bindSlots(id, slots, frame)
	for _, eye := range change.EndTurnStates {
		t.acceptEndTurnState(id, eye)
	}
	t.report.LabelReorders++
	t.presentPaint(frame)
	return true, t.window.refreshCursor()
}

func (t *DialogTree) composeSlots(id uint64, previous []int) screenSlots {
	count := len(previous)
	slots := screenSlots{make([]int, count), make([]int, count)}
	for i, old := range previous {
		mounted := t.physicalSlot(id, old)
		slots.physical[i] = mounted
		slots.logical[mounted] = i
	}
	return slots
}

func (t *DialogTree) bindSlots(id uint64, slots screenSlots, frame *gfc.Frame) {
	for node, target := range t.buttonTargets {
		if target.input.Dialog != id {
			continue
		}
		target.input.Control = slots.logical[t.physicalSlot(id, target.input.Control)]
		target.input.Frame = frame
		t.buttonTargets[node] = target
	}

	for node, hover := range t.hoverTargets {
		if hover.Dialog == id {
			in := *hover
			in.Control = slots.logical[t.physicalSlot(id, in.Control)]
			in.Frame = frame
			t.hoverTargets[node] = &in
		}
	}

	for _, h := range t.help {
		if h.local == nil || h.area.Local[0] != id {
			continue
		}
		if in := t.hoverTargets[h.local]; in != nil {
			if in.HelpSource() == h.area.HelpSource {
				continue
			}
		}
		delete(t.staticTips.targets, h.local)
		h.local = nil
		t.reportHelp()
	}
	if t.slotOrders == nil {
		t.slotOrders = make(map[uint64]screenSlots)
	}
	t.slotOrders[id] = slots
}
