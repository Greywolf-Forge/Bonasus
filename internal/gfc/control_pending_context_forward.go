package gfc

import "errors"

func forwardPendingContext(host ControlPendingContextHost, self ActivityRef, target ControlFocusTarget, incoming ControlPendingInput, event uint16) (result ControlPendingResult, err error) {
	if !target.Present || target.Ref == self {
		return result, ErrControlPendingAdapter
	}
	message := ControlPendingLocalMessage{Event: event}
	if incoming.P0DWORD() != 0 {
		return result, ErrControlPendingRegionProfile
	}
	p1, ok := incoming.(ControlPendingP1Input)
	if !ok || p1 == nil {
		return result, ErrControlPendingAdapter
	}
	object, allocationErr := host.AllocatePendingRegionObject()
	if object == nil {
		if allocationErr == nil {
			allocationErr = ErrControlPendingAdapter
		}
		return result, allocationErr
	}
	view := object.PendingRegionView()
	if view.region == nil {
		panic(ErrControlPendingAdapter)
	}
	view.region.initEmpty()
	defer func() {

		err = errors.Join(err, object.ReleasePendingRegion())
		if message.Flags&0x24924 != 0 {
			err = errors.Join(err, releaseControlPendingLocalPayloads(host, &message))
		}
		live, after := host.Current(self)
		err = errors.Join(err, after)
		result.Completed = result.Completed && live && err == nil
	}()
	live, err := pendingContextAfter(host, self, allocationErr)
	if err != nil || !live {
		return result, err
	}
	value := object.PendingRegionDWORD()
	if value == 0 {
		return result, ErrControlPendingAdapter
	}
	mem := host.PendingRegionMemory().memory
	if mem == nil {
		return result, ErrControlPendingAdapter
	}
	complete, err := buildPendingContextRegion(host, self, target, view.region, mem)
	if err != nil || !complete {
		return result, err
	}
	message.Flags = (message.Flags &^ uint32(3)) | 4
	message.P[0] = value
	callErr := object.RetainPendingRegion()
	live, err = pendingContextAfter(host, self, callErr)
	if err != nil || !live {
		return result, err
	}

	incomingP1 := p1.P1DWORD()
	if message.Flags&0x38 == 0x20 && message.P[1] != 0 {
		err = host.ReleasePendingLocalPayload(message.P[1])
	}
	message.Flags &^= 0x38
	message.P[1] = incomingP1
	live, after := host.Current(self)
	err = errors.Join(err, after)
	if err != nil || !live {
		return result, err
	}
	live, err = host.Current(target.Ref)
	if err != nil || !live {
		return result, err
	}
	result.Forwarded = true
	result.Value, result.Completed, err = host.ForwardPendingContextMessage(self, target.Ref, &message)
	return result, err
}
