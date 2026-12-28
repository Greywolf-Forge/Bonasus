package gfc

import "errors"

var ErrControlPendingRegionProfile = errors.New("Control pending context requires the reached nil-P0/base-region profile")

type ControlPendingRegionView struct{ region *controlRegion }
type ControlPendingRegionMemory struct{ memory controlRegionStorage }

type ControlPendingRegionImplementation uint8

const (
	ControlPendingRegionUnsupported ControlPendingRegionImplementation = iota
	ControlPendingRegionBase
)

type ControlPendingP1Input interface{ P1DWORD() uint32 }

type ManagerPendingContextFields interface {
	ManagerPendingP0
	P1DWORD() uint32
	SetP1DWORD(uint32)
	ReleaseP1(uint32) error
	BorrowCapturedP0Region(uint32) (ControlPendingRegionView, error)
}

type ManagerPendingContextEnvelope interface {
	ManagerPendingEnvelope
	TargetsContext(ControlFocusTarget) bool
}

type ControlPendingRegionObject interface {
	PendingRegionDWORD() uint32
	PendingRegionView() ControlPendingRegionView
	RetainPendingRegion() error
	ReleasePendingRegion() error
}

type ControlPendingContextHost interface {
	ControlContextHost
	OwnContextProperty(ActivityRef) (ControlContextProperty, error)
	PendingRegionMemory() ControlPendingRegionMemory
	PendingRegionImplementation(ActivityRef) (ControlPendingRegionImplementation, error)
	AllocatePendingRegionObject() (ControlPendingRegionObject, error)
	ForwardPendingContextMessage(sourceSelf, target ActivityRef, local *ControlPendingLocalMessage) (value uint32, completed bool, err error)
	ReleasePendingLocalPayload(uint32) error
}

func pendingContextAfter(host ControlPendingContextHost, self ActivityRef, callErr error) (bool, error) {
	live, err := host.Current(self)
	err = errors.Join(callErr, err)
	return live && err == nil, err
}

func pendingContextProperty(host ControlPendingContextHost, target ControlFocusTarget) (ControlContextProperty, bool, error) {
	if !target.Present {
		return nil, true, nil
	}
	live, err := host.Current(target.Ref)
	if err != nil || !live {
		return nil, false, err
	}
	p, err := host.OwnContextProperty(target.Ref)
	if p == nil && err == nil {
		err = ErrControlContextAdapter
	}
	return p, err == nil, err
}

func pendingContextBounds(host ControlPendingContextHost, self, node ActivityRef, target ControlFocusTarget) (ControlBounds, bool, error) {
	p, complete, err := pendingContextProperty(host, target)
	if err != nil || !complete {
		return ControlBounds{}, false, err
	}
	b, complete, callErr := ReadControlBoundsRelativeToProperty(host, node, p)
	live, err := pendingContextAfter(host, self, callErr)
	return b, complete && live && err == nil, err
}

func fillPendingRegionBaseZero(host ControlPendingContextHost, self ActivityRef, dst *controlRegion, mem controlRegionStorage) (bool, error) {
	live, err := host.Current(self)
	if err != nil || !live {
		return false, err
	}
	impl, err := host.PendingRegionImplementation(self)
	if err != nil {
		return false, err
	}
	if impl != ControlPendingRegionBase {
		return false, ErrControlPendingRegionProfile
	}
	rect, err := host.ReadControlRect(self)
	if err != nil {
		return false, err
	}
	dst.assignInclusive(mem, ControlBounds{0, 0, rect.Width - 1, rect.Height - 1})
	return true, nil
}

func buildPendingContextRegion(host ControlPendingContextHost, self ActivityRef, target ControlFocusTarget, dst *controlRegion, mem controlRegionStorage) (bool, error) {
	complete, err := fillPendingRegionBaseZero(host, self, dst, mem)
	if err != nil || !complete {
		return false, err
	}
	b, complete, err := pendingContextBounds(host, self, self, target)
	if err != nil || !complete {
		return false, err
	}
	dst.offset(b.Left, b.Top)
	parent, callErr := host.FocusParentControl(self)
	live, err := pendingContextAfter(host, self, callErr)
	if err != nil || !live {
		return false, err
	}
	if !parent.Present {
		return true, nil
	}
	words, err := host.ReadFocusWords(self)
	if err != nil {
		return false, err
	}
	if words.Dynamic&0x100 != 0 || words.Dynamic&0x08000000 != 0 {
		return true, nil
	}
	b, complete, err = pendingContextBounds(host, self, parent.Ref, target)
	if err != nil || !complete {
		return false, err
	}
	dst.clipSingleInclusive(mem, b)
	return true, nil
}
