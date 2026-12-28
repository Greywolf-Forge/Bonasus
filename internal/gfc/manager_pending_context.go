package gfc

import "errors"

func consumePendingContextP1(queued ManagerPendingContextFields, incoming ControlPendingP1Input) (err error) {
	combined := queued.P1DWORD() | incoming.P1DWORD()
	if queued.FlagsDWORD()&0x38 == 0x20 {
		if value := queued.P1DWORD(); value != 0 {
			err = queued.ReleaseP1(value)
		}
	}

	queued.SetFlagsDWORD(queued.FlagsDWORD() &^ uint32(0x38))
	queued.SetP1DWORD(combined)
	return err
}

func mergePendingContextRegion(host ControlPendingContextHost, self ActivityRef, target ControlFocusTarget, queued ManagerPendingContextFields, captured uint32) (completed bool, err error) {
	view, err := queued.BorrowCapturedP0Region(captured)
	if err != nil {
		return false, err
	}
	if view.region == nil {
		return false, ErrControlPendingAdapter
	}
	mem := host.PendingRegionMemory().memory
	if mem == nil {
		return false, ErrControlPendingAdapter
	}
	var local controlRegion
	local.initEmpty()
	defer local.disposeStorage(mem)
	complete, err := buildPendingContextRegion(host, self, target, &local, mem)
	if err != nil || !complete {
		return false, err
	}
	view.region.unionLocal(mem, &local)
	return true, nil
}

func coalescePendingContext(host ControlPendingContextHost, self ActivityRef, target ControlFocusTarget, p0 ManagerPendingP0, incoming ControlPendingInput) (handled, completed bool, err error) {
	queued, ok := p0.(ManagerPendingContextFields)
	if !ok || queued == nil {
		return false, false, ErrControlPendingAdapter
	}
	p1, ok := incoming.(ControlPendingP1Input)
	if !ok || p1 == nil {
		return false, false, ErrControlPendingAdapter
	}
	oldP0 := queued.P0DWORD()
	incomingP0 := incoming.P0DWORD()
	if incomingP0 != 0 {
		return false, false, ErrControlPendingRegionProfile
	}
	if target.Present && target.Ref == self {
		if oldP0 != 0 {
			if queued.FlagsDWORD()&7 == 4 {
				if value := queued.P0DWORD(); value != 0 {
					err = queued.ReleaseP0(value)
				}
			}
			queued.SetFlagsDWORD((queued.FlagsDWORD() &^ uint32(3)) | 4)
			queued.SetP0DWORD(0)
		}
	} else if oldP0 != 0 {
		complete, e := mergePendingContextRegion(host, self, target, queued, oldP0)
		if e != nil || !complete {
			return false, false, e
		}
	}

	err = errors.Join(err, consumePendingContextP1(queued, p1))
	return true, err == nil, err
}
