//go:build libgodot && linux && amd64 && cgo

package window

import (
	"unsafe"

	"bonasusx5/internal/gfc"
)

type activityCheckpoint struct {
	ref     activityRef
	dynamic uint32
	child   focusTarget
}
type activityLocal struct {
	after, activation uint64
	ref               activityRef
	next              *activityLocal
}
type activityTail struct {
	before      []activityCheckpoint
	owner       activityRef
	first, last *activityLocal
	count       uint64
}

func (a *windowActivity) admitsActivity(count, controls, locals uint64, checkpoint bool) bool {

	left := a.localBytes
	take := func(n, size uint64) bool {
		if n > left/size {
			return false
		}
		left -= n * size
		return true
	}
	const nodeSize = unsafe.Sizeof(activityControl{}) + unsafe.Sizeof(nativeControlReceiver{}) + unsafe.Sizeof(nativeMessageBacking{}) + unsafe.Sizeof(activityRef{}) + unsafe.Sizeof((*activityControl)(nil))
	return take(controls, uint64(nodeSize)) && take(count, uint64(unsafe.Sizeof(gfc.ActivityOp{}))) && take(locals, uint64(unsafe.Sizeof(activityLocal{}))) && (!checkpoint || take(controls, uint64(unsafe.Sizeof(activityCheckpoint{}))))
}
func (a *windowActivity) plainFocus(ref activityRef) bool {
	n := a.nodes[ref]
	return n != nil && ref.Allocation != 0 && n.words.Primary&0x1f3 == 0 && n.words.Dynamic&0x01000000 != 0 && len(n.receiver.maps) == 0 && len(n.receiver.backing.children) == 0
}
func (a *windowActivity) fence(current *gfc.Frame, ref activityRef, activation uint64) error {
	seq := current.ActivitySequence()
	start := a.accepted.ActivitySequence()
	tail := &a.tail
	if seq < start || tail.last != nil && seq < tail.last.after {
		return gfc.ErrActivityRange
	}
	if seq == start {
		return nil
	}

	if a.keyboard == nil || !a.plainFocus(a.keyboard.ref) || !a.plainFocus(ref) || a.window.nativeMessages.filters.Len() != 0 {
		return errActivityProfile
	}
	if !a.admitsActivity(seq-start, uint64(len(a.nodes)), tail.count+1, true) {
		return gfc.ErrActivityCapacity
	}
	if e := current.ActivitySince(a.accepted, func(_ uint64, op gfc.ActivityOp) error {
		if op.Kind != gfc.ActivityFocusRequest || op.Reason != 0 || !a.plainFocus(op.Target) {
			return errActivityProfile
		}
		return nil
	}); e != nil {
		return e
	}
	if tail.first == nil {
		tail.before = make([]activityCheckpoint, 0, len(a.nodes))
		for id, n := range a.nodes {
			tail.before = append(tail.before, activityCheckpoint{id, n.words.Dynamic, n.child})
		}
		tail.owner = a.keyboard.ref
	}
	local := &activityLocal{after: seq, ref: ref, activation: activation}
	if tail.last == nil {
		tail.first = local
	} else {
		tail.last.next = local
	}
	tail.last = local
	tail.count++
	return nil
}
func (a *windowActivity) restoreCheckpoint() error {
	if a.tail.first == nil {
		return nil
	}
	if e := a.ReplaceKeyboardOwner(a.tail.owner, a.tail.owner, true); e != nil {
		return e
	}
	for _, before := range a.tail.before {
		n, e := a.lookup(before.ref)
		if e != nil {
			return e
		}
		n.words.Dynamic, n.child = before.dynamic, before.child
	}
	return nil
}
