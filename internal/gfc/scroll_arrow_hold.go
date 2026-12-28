package gfc

import "fmt"

type ScrollArrowHold struct {
	next   int64
	repeat int64
	first  bool
	active bool
}

func (h *ScrollArrowHold) Begin(now int64, first, repeat uint32) error {
	*h = ScrollArrowHold{}
	if repeat == 0 {
		return fmt.Errorf("Scroll arrow Repeat0 requires global timer-owner ordering")
	}
	h.next = now + int64(first)
	h.repeat = int64(repeat)
	h.first, h.active = true, true
	return nil
}

func (h *ScrollArrowHold) Advance(snapshot int64, inside bool, armNow func() int64) bool {
	if !h.active || snapshot < h.next {
		return false
	}
	if h.first {
		h.first = false
		h.next = armNow() + h.repeat
		return false
	}

	h.next = snapshot + h.repeat
	return inside
}

func (h *ScrollArrowHold) Active() bool { return h.active }
func (h *ScrollArrowHold) Cancel()      { *h = ScrollArrowHold{} }
