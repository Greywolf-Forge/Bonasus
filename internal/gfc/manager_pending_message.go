package gfc

import "errors"

func consumePendingP0(queued ManagerPendingP0, incoming ControlPendingInput) (err error) {
	if queued == nil {
		return ErrControlPendingAdapter
	}
	oldValue, incomingValue := queued.P0DWORD(), incoming.P0DWORD()
	if queued.FlagsDWORD()&7 == 4 {
		if pointer := queued.P0DWORD(); pointer != 0 {
			err = queued.ReleaseP0(pointer)
		}
	}
	queued.SetFlagsDWORD(queued.FlagsDWORD() &^ uint32(7))
	queued.SetP0DWORD(oldValue | incomingValue)
	return err
}

func scanPendingPolicy(host ControlPendingHost, self ActivityRef, target ControlFocusTarget, queued ManagerPendingEnvelope, event uint16) (ControlPendingSlot, bool, error) {
	id, err := host.RuntimeEvent(ControlPendingContext)
	if err != nil {
		return 0, false, err
	}
	if event == id {
		if _, ok := host.(ControlPendingContextHost); !ok {
			return 0, false, ErrControlPendingEvent
		}
		contextEnvelope, ok := queued.(ManagerPendingContextEnvelope)
		if !ok || contextEnvelope == nil {
			return 0, false, ErrControlPendingAdapter
		}
		return ControlPendingContext, contextEnvelope.TargetsContext(target), nil
	}
	if !queued.TargetsControl(self) {
		return 0, false, nil
	}
	for _, slot := range []ControlPendingSlot{ControlPendingOR200, ControlPendingPreserve800, ControlPendingOther1000, ControlPendingOR400} {
		id, err = host.RuntimeEvent(slot)
		if err != nil {
			return 0, false, err
		}
		if event != id {
			continue
		}
		if slot == ControlPendingOther1000 {
			return 0, false, ErrControlPendingEvent
		}
		return slot, true, nil
	}
	return 0, false, ErrControlPendingEvent
}

func (q *ManagerQueue) coalesceControlPending(host ControlPendingHost, self ActivityRef, target ControlFocusTarget, incoming ControlPendingInput, acquireErr error) (handled, complete bool, err error) {
	q.active++
	defer func() { q.active-- }()
	defer func() {
		err = errors.Join(err, host.ReleasePendingQueue(self))
		queueLive, queueErr := q.current()
		controlLive, controlErr := host.Current(self)
		err = errors.Join(err, queueErr, controlErr)
		complete = complete && queueLive && controlLive && err == nil
	}()
	if acquireErr != nil {
		return false, false, acquireErr
	}
	if q.borrowed {
		return false, false, ErrManagerQueueBorrow
	}
	queueLive, queueErr := q.current()
	controlLive, controlErr := host.Current(self)
	if err = errors.Join(queueErr, controlErr); err != nil || !queueLive || !controlLive {
		return false, false, err
	}
	q.borrowed = true
	defer func() { q.borrowed = false }()
	end := len(q.pending)
	if end == 0 {
		return false, true, nil
	}
	event := incoming.EventWORD()
	for index := 0; index < end; index++ {
		queued, ok := q.pending[index].(ManagerPendingEnvelope)
		if !ok || queued == nil {
			return false, false, ErrControlPendingAdapter
		}
		if queued.EventWORD() != event {
			continue
		}
		policy, matched, err := scanPendingPolicy(host, self, target, queued, event)
		if err != nil {
			return false, false, err
		}
		if !matched {
			continue
		}
		if policy == ControlPendingPreserve800 {
			return true, true, nil
		}
		p0 := queued.PendingP0()
		if p0 == nil {
			return false, false, ErrControlPendingAdapter
		}
		if policy == ControlPendingContext {
			contextHost, ok := host.(ControlPendingContextHost)
			if !ok {
				return false, false, ErrControlPendingEvent
			}
			return coalescePendingContext(contextHost, self, target, p0, incoming)
		}
		err = consumePendingP0(p0, incoming)
		return true, err == nil, err
	}
	return false, true, nil
}
