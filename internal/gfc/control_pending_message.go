package gfc

import "errors"

var (
	ErrControlPendingAdapter = errors.New("Control pending-message adapter is incomplete")
	ErrControlPendingEvent   = errors.New("Control pending-message branch is outside admitted pending policies")
)

type ControlPendingSlot uint8

const (
	ControlPendingContext ControlPendingSlot = iota
	ControlPendingLayoutSet
	ControlPendingOR200
	ControlPendingPreserve800
	ControlPendingOR400
	ControlPendingOther1000
)

type ControlPendingInput interface {
	EventWORD() uint16
	P0DWORD() uint32
}

type ManagerPendingP0 interface {
	P0DWORD() uint32
	FlagsDWORD() uint32
	ReleaseP0(uint32) error
	SetFlagsDWORD(uint32)
	SetP0DWORD(uint32)
}

type ManagerPendingEnvelope interface {
	ManagerEnvelope
	EventWORD() uint16
	TargetsControl(ActivityRef) bool
	PendingP0() ManagerPendingP0
}

type ControlPendingHost interface {
	Current(ActivityRef) (bool, error)
	HasManager(ActivityRef) (bool, error)
	RuntimeEvent(ControlPendingSlot) (uint16, error)
	PendingFlags(ActivityRef) uint32
	StorePendingFlags(ActivityRef, uint32)
	AcquirePendingQueue(ActivityRef) (*ManagerQueue, error)
	ReleasePendingQueue(ActivityRef) error
	ForwardPendingMessage(ActivityRef, ControlPendingInput) (value uint32, complete bool, err error)
}

type ManagerPendingAccess interface {
	HasPendingEntries() bool
	UnlockPending() error
	WakePending() error
}

func ReleaseManagerPendingAccess(manager ManagerPendingAccess) error {
	if manager == nil {
		return ErrControlPendingAdapter
	}
	hadEntries := manager.HasPendingEntries()
	err := manager.UnlockPending()
	if hadEntries {
		err = errors.Join(err, manager.WakePending())
	}
	return err
}

type ControlPendingResult struct {
	Value     uint32
	Coalesced bool
	Forwarded bool
	Completed bool
}

func pendingEntryPolicy(host ControlPendingHost, event uint16) (ControlPendingSlot, uint32, error) {

	for _, slot := range []ControlPendingSlot{ControlPendingContext, ControlPendingLayoutSet} {
		id, err := host.RuntimeEvent(slot)
		if err != nil {
			return 0, 0, err
		}
		if event == id {
			if slot == ControlPendingContext {
				if _, ok := host.(ControlPendingContextHost); ok {
					return slot, 0, nil
				}
			}
			return 0, 0, ErrControlPendingEvent
		}
	}
	for _, candidate := range []struct {
		slot ControlPendingSlot
		mask uint32
	}{{ControlPendingOR200, 0x200}, {ControlPendingPreserve800, 0x800}, {ControlPendingOR400, 0x400}} {
		id, err := host.RuntimeEvent(candidate.slot)
		if err != nil {
			return 0, 0, err
		}
		if event == id {
			return candidate.slot, candidate.mask, nil
		}
	}
	return 0, 0, ErrControlPendingEvent
}

func ForwardControlPendingMessage(host ControlPendingHost, self ActivityRef, incoming ControlPendingInput) (result ControlPendingResult, err error) {
	if host == nil || incoming == nil {
		return result, ErrControlPendingAdapter
	}
	defer func() {
		live, after := host.Current(self)
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	live, err := host.Current(self)
	if err != nil || !live {
		return result, err
	}
	attached, err := host.HasManager(self)
	if err != nil {
		return result, err
	}
	if !attached {
		result.Completed = true
		return result, nil
	}
	entryPolicy, mask, err := pendingEntryPolicy(host, incoming.EventWORD())
	if err != nil {
		return result, err
	}
	var target ControlFocusTarget
	needScan := entryPolicy == ControlPendingContext
	if needScan {
		contextHost, ok := host.(ControlPendingContextHost)
		if !ok {
			return result, ErrControlPendingEvent
		}
		resolved, e := ResolveControlContextTarget(contextHost, self)
		if e != nil || !resolved.Completed {
			return result, e
		}
		target = ControlFocusTarget{Ref: resolved.Target, Present: resolved.Present}
	} else {
		flags := host.PendingFlags(self)
		if flags&mask == 0 {
			host.StorePendingFlags(self, flags|mask)
		} else {
			needScan = true
		}
	}
	if needScan {
		queue, acquireErr := host.AcquirePendingQueue(self)
		if queue == nil {
			if acquireErr != nil {
				return result, acquireErr
			}
		} else {
			var complete bool
			result.Coalesced, complete, err = queue.coalesceControlPending(host, self, target, incoming, acquireErr)
			if result.Coalesced {
				result.Value = 1
			}
			if err != nil || !complete {
				return result, err
			}
			if result.Coalesced {
				result.Completed = true
				return result, nil
			}
		}
	}
	live, err = host.Current(self)
	if err != nil || !live {
		return result, err
	}

	contextWord, err := host.RuntimeEvent(ControlPendingContext)
	if err != nil {
		return result, err
	}
	if incoming.EventWORD() == contextWord && target.Present && target.Ref != self {
		contextHost, ok := host.(ControlPendingContextHost)
		if !ok {
			return result, ErrControlPendingEvent
		}
		return forwardPendingContext(contextHost, self, target, incoming, contextWord)
	}
	result.Forwarded = true
	result.Value, result.Completed, err = host.ForwardPendingMessage(self, incoming)
	return result, err
}
