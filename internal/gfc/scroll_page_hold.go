package gfc

import "fmt"

type ScrollPageHold struct {
	next, repeat  int64
	first, active bool
}

func (h *ScrollPageHold) Begin(now int64, first, repeat, repeatAfterFirst uint32) error {
	*h = ScrollPageHold{}
	if first != 0 {
		if repeatAfterFirst == 0 {
			return fmt.Errorf("Scroll page Repeat0 requires global timer-owner ordering")
		}
		h.next, h.repeat, h.first, h.active = now+int64(first), int64(repeatAfterFirst), true, true
	} else if repeat != 0 {
		h.next, h.repeat, h.active = now+int64(repeat), int64(repeat), true
	}
	return nil
}

func (h *ScrollPageHold) Advance(snapshot int64, armNow func() int64) bool {
	if !h.active || snapshot < h.next {
		return false
	}
	if h.first {
		h.first = false
		h.next = armNow() + h.repeat
	} else {
		h.next = snapshot + h.repeat
	}
	return true
}

func (h ScrollPageHold) Active() bool { return h.active }
func (h *ScrollPageHold) Cancel()     { *h = ScrollPageHold{} }
